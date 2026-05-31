package anomaly

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"math"
	"sync"
	"time"

	"github.com/ebpf-profiler/profiler/backend/internal/models"
)

const (
	FeatureVectorSize    = 16
	MinTrainingSamples   = 100
	MaxTrainingSamples   = 5000
	DefaultDetectInterval = 5 * time.Second
	RetrainInterval      = 5 * time.Minute
)

type StackFeature struct {
	StackHash      string
	Comm           string
	FeatureVector  FeatureVector
	DurationNs     uint64
	Count          uint64
	FirstSeen      time.Time
	LastSeen       time.Time
	AnomalyScore   float64
	IsAnomaly      bool
}

type AnomalyResult struct {
	Timestamp     time.Time              `json:"timestamp"`
	Anomalies     []AnomalousStack      `json:"anomalies"`
	TotalStacks   int                    `json:"total_stacks"`
	AnomalyCount  int                    `json:"anomaly_count"`
	Threshold     float64                `json:"threshold"`
	ModelTrained  bool                   `json:"model_trained"`
}

type AnomalousStack struct {
	StackHash    string  `json:"stack_hash"`
	Comm         string  `json:"comm"`
	Score        float64 `json:"score"`
	DurationNs   uint64  `json:"duration_ns"`
	Count        uint64  `json:"count"`
	Severity     string  `json:"severity"`
	Description  string  `json:"description"`
	Path         []uint64 `json:"path,omitempty"`
}

type Detector struct {
	forest          *IsolationForest
	stackFeatures   map[string]*StackFeature
	trainingData    []FeatureVector
	stackPathMap    map[string][]uint64
	mu              sync.RWMutex
	anomalyChan     chan *AnomalyResult
	stackEventChan  chan *models.StackEvent
	lastRetrain     time.Time
	isTraining      bool
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

func NewDetector(numTrees, sampleSize int, contamination float64) *Detector {
	ctx, cancel := context.WithCancel(context.Background())
	return &Detector{
		forest:         NewIsolationForest(numTrees, sampleSize, contamination),
		stackFeatures:  make(map[string]*StackFeature),
		trainingData:   make([]FeatureVector, 0, MaxTrainingSamples),
		stackPathMap:   make(map[string][]uint64),
		anomalyChan:    make(chan *AnomalyResult, 16),
		stackEventChan: make(chan *models.StackEvent, 4096),
		ctx:            ctx,
		cancel:         cancel,
	}
}

func (d *Detector) Start() {
	d.wg.Add(3)
	go d.processEvents()
	go d.detectLoop()
	go d.retrainLoop()
	log.Println("Anomaly detector started")
}

func (d *Detector) Stop() {
	d.cancel()
	d.wg.Wait()
	close(d.anomalyChan)
	close(d.stackEventChan)
	log.Println("Anomaly detector stopped")
}

func (d *Detector) ProcessStackEvent(event *models.StackEvent) {
	select {
	case d.stackEventChan <- event:
	default:
		select {
		case <-d.stackEventChan:
			d.stackEventChan <- event
		default:
		}
	}
}

func (d *Detector) GetAnomalyChan() <-chan *AnomalyResult {
	return d.anomalyChan
}

func (d *Detector) processEvents() {
	defer d.wg.Done()

	for {
		select {
		case <-d.ctx.Done():
			return
		case event := <-d.stackEventChan:
			d.extractAndStoreFeature(event)
		}
	}
}

func (d *Detector) extractAndStoreFeature(event *models.StackEvent) {
	stackHash := hashStack(event)

	feature := extractFeatures(event)

	d.mu.Lock()
	defer d.mu.Unlock()

	if existing, ok := d.stackFeatures[stackHash]; ok {
		existing.DurationNs += event.DurationNs
		existing.Count += event.Count
		existing.LastSeen = time.Now()
		existing.FeatureVector = updateFeatures(existing.FeatureVector, feature, event.DurationNs)
	} else {
		now := time.Now()
		sf := &StackFeature{
			StackHash:     stackHash,
			Comm:          nullTerminatedString(event.Comm[:]),
			FeatureVector: feature,
			DurationNs:    event.DurationNs,
			Count:         event.Count,
			FirstSeen:     now,
			LastSeen:      now,
		}
		d.stackFeatures[stackHash] = sf

		path := make([]uint64, 0, event.KernelStackLen+event.UserStackLen)
		for i := uint32(0); i < event.KernelStackLen && i < models.MaxStackDepth; i++ {
			path = append(path, event.KernelStack[i])
		}
		for i := uint32(0); i < event.UserStackLen && i < models.MaxStackDepth; i++ {
			path = append(path, event.UserStack[i])
		}
		d.stackPathMap[stackHash] = path

		if !d.forest.IsTrained() && len(d.trainingData) < MaxTrainingSamples {
			d.trainingData = append(d.trainingData, feature)

			if len(d.trainingData) >= MinTrainingSamples && !d.isTraining {
				go d.trainModel()
			}
		}
	}
}

func (d *Detector) trainModel() {
	d.mu.Lock()
	if d.isTraining || len(d.trainingData) < MinTrainingSamples {
		d.mu.Unlock()
		return
	}
	d.isTraining = true
	trainingData := make([]FeatureVector, len(d.trainingData))
	copy(trainingData, d.trainingData)
	d.mu.Unlock()

	log.Printf("Training isolation forest with %d samples...", len(trainingData))
	d.forest.Train(trainingData)
	d.lastRetrain = time.Now()
	log.Printf("Isolation forest trained, threshold: %.4f", d.forest.GetThreshold())

	d.mu.Lock()
	d.isTraining = false
	d.mu.Unlock()
}

func (d *Detector) detectLoop() {
	defer d.wg.Done()

	ticker := time.NewTicker(DefaultDetectInterval)
	defer ticker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			if !d.forest.IsTrained() {
				continue
			}
			result := d.detectAnomalies()
			if result != nil && result.AnomalyCount > 0 {
				select {
				case d.anomalyChan <- result:
				default:
					select {
					case <-d.anomalyChan:
						d.anomalyChan <- result
					default:
					}
				}
			}
		}
	}
}

func (d *Detector) retrainLoop() {
	defer d.wg.Done()

	ticker := time.NewTicker(RetrainInterval)
	defer ticker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			d.mu.Lock()
			if len(d.stackFeatures) >= MinTrainingSamples && !d.isTraining {
				d.trainingData = d.trainingData[:0]
				for _, sf := range d.stackFeatures {
					if len(d.trainingData) >= MaxTrainingSamples {
						break
					}
					d.trainingData = append(d.trainingData, sf.FeatureVector)
				}
				go d.trainModel()
			}
			d.mu.Unlock()
		}
	}
}

func (d *Detector) detectAnomalies() *AnomalyResult {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if len(d.stackFeatures) == 0 {
		return nil
	}

	result := &AnomalyResult{
		Timestamp:    time.Now(),
		TotalStacks:  len(d.stackFeatures),
		Threshold:    d.forest.GetThreshold(),
		ModelTrained: d.forest.IsTrained(),
	}

	threshold := d.forest.GetThreshold()

	for _, sf := range d.stackFeatures {
		tp := d.forest.Detect(sf.FeatureVector)
		sf.AnomalyScore = tp.AnomalyScore
		sf.IsAnomaly = tp.AnomalyScore > threshold

		if sf.IsAnomaly {
			anomaly := AnomalousStack{
				StackHash:  sf.StackHash,
				Comm:       sf.Comm,
				Score:      sf.AnomalyScore,
				DurationNs: sf.DurationNs,
				Count:      sf.Count,
				Severity:   getSeverity(sf.AnomalyScore, threshold),
				Path:       d.stackPathMap[sf.StackHash],
			}
			anomaly.Description = describeAnomaly(sf, anomaly.Severity)
			result.Anomalies = append(result.Anomalies, anomaly)
		}
	}

	result.AnomalyCount = len(result.Anomalies)

	if result.AnomalyCount > 0 {
		for i := range result.Anomalies {
			for j := i + 1; j < len(result.Anomalies); j++ {
				if result.Anomalies[i].Score < result.Anomalies[j].Score {
					result.Anomalies[i], result.Anomalies[j] = result.Anomalies[j], result.Anomalies[i]
				}
			}
		}
		if len(result.Anomalies) > 10 {
			result.Anomalies = result.Anomalies[:10]
		}
	}

	return result
}

func extractFeatures(event *models.StackEvent) FeatureVector {
	vec := make(FeatureVector, FeatureVectorSize)

	vec[0] = float64(event.DurationNs)
	vec[1] = float64(event.Count)
	vec[2] = float64(event.KernelStackLen)
	vec[3] = float64(event.UserStackLen)
	vec[4] = float64(event.KernelStackLen + event.UserStackLen)
	vec[5] = float64(event.PID)
	vec[6] = float64(event.TGID)
	vec[7] = float64(event.CPU)

	if event.KernelStackLen > 0 {
		vec[8] = float64(event.KernelStack[0])
		if event.KernelStackLen > 1 {
			vec[9] = float64(event.KernelStack[1])
		}
	}

	if event.UserStackLen > 0 {
		vec[10] = float64(event.UserStack[0])
		if event.UserStackLen > 1 {
			vec[11] = float64(event.UserStack[1])
		}
	}

	if event.Count > 0 {
		vec[12] = float64(event.DurationNs) / float64(event.Count)
	}

	if event.KernelStackLen > 0 && event.UserStackLen > 0 {
		vec[13] = float64(event.KernelStackLen) / float64(event.UserStackLen)
	}

	var kernelSum, userSum uint64
	for i := uint32(0); i < event.KernelStackLen && i < models.MaxStackDepth; i++ {
		kernelSum += event.KernelStack[i]
	}
	for i := uint32(0); i < event.UserStackLen && i < models.MaxStackDepth; i++ {
		userSum += event.UserStack[i]
	}
	vec[14] = float64(kernelSum)
	vec[15] = float64(userSum)

	for i := range vec {
		if math.IsInf(vec[i], 0) || math.IsNaN(vec[i]) {
			vec[i] = 0
		}
	}

	return vec
}

func updateFeatures(oldVec, newVec FeatureVector, durationNs uint64) FeatureVector {
	updated := make(FeatureVector, len(oldVec))
	for i := range oldVec {
		updated[i] = (oldVec[i]*0.9 + newVec[i]*0.1)
	}
	return updated
}

func hashStack(event *models.StackEvent) string {
	h := sha256.New()

	h.Write([]byte{byte(event.KernelStackLen), byte(event.UserStackLen)})

	for i := uint32(0); i < event.KernelStackLen && i < models.MaxStackDepth; i++ {
		var b [8]byte
		for j := 0; j < 8; j++ {
			b[j] = byte(event.KernelStack[i] >> (8 * j))
		}
		h.Write(b[:])
	}

	for i := uint32(0); i < event.UserStackLen && i < models.MaxStackDepth; i++ {
		var b [8]byte
		for j := 0; j < 8; j++ {
			b[j] = byte(event.UserStack[i] >> (8 * j))
		}
		h.Write(b[:])
	}

	return hex.EncodeToString(h.Sum(nil))[:16]
}

func getSeverity(score, threshold float64) string {
	ratio := score / threshold
	switch {
	case ratio >= 3.0:
		return "critical"
	case ratio >= 2.0:
		return "high"
	case ratio >= 1.5:
		return "medium"
	default:
		return "low"
	}
}

func describeAnomaly(sf *StackFeature, severity string) string {
	switch severity {
	case "critical":
		return "检测到严重异常调用栈模式，可能存在死循环或递归暴涨"
	case "high":
		return "检测到高异常分数调用栈，执行时间模式异常"
	case "medium":
		return "检测到中度异常调用栈，建议关注"
	default:
		return "检测到轻度异常调用栈模式"
	}
}

func nullTerminatedString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func (d *Detector) GetModelStatus() (bool, float64, int) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.forest.IsTrained(), d.forest.GetThreshold(), len(d.stackFeatures)
}
