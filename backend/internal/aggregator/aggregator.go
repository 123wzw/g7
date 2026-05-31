package aggregator

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/ebpf-profiler/profiler/backend/internal/models"
)

type Aggregator struct {
	mu              sync.RWMutex
	processMap      map[uint32]*processState
	cpuMap          map[uint32]*cpuState
	stackSamples    map[string]uint64
	aggregatedData  chan *models.AggregatedData
	interval        time.Duration
	numCPUs         int
}

type processState struct {
	lastTotalCPU    uint64
	lastUserCPU     uint64
	lastSystemCPU   uint64
	lastSampleTime  time.Time
	currentSample   *models.ProcessStats
}

type cpuState struct {
	lastTotalTime   uint64
	lastBusyTime    uint64
	lastSampleTime  time.Time
	contextSwitches uint64
}

func NewAggregator(numCPUs int, interval time.Duration) *Aggregator {
	return &Aggregator{
		processMap:     make(map[uint32]*processState),
		cpuMap:         make(map[uint32]*cpuState),
		stackSamples:   make(map[string]uint64),
		aggregatedData: make(chan *models.AggregatedData, 60),
		interval:       interval,
		numCPUs:        numCPUs,
	}
}

func (a *Aggregator) ProcessCPUSample(sample *models.CPUSample) {
	a.mu.Lock()
	defer a.mu.Unlock()

	state, exists := a.processMap[sample.TGID]
	if !exists {
		state = &processState{}
		a.processMap[sample.TGID] = state
	}

	now := time.Now()
	stats := &models.ProcessStats{
		TGID:        sample.TGID,
		PID:         sample.PID,
		Comm:        nullTerminatedString(sample.Comm[:]),
		UserCPU:     sample.UserTimeNs,
		SystemCPU:   sample.SystemTimeNs,
		TotalCPU:    sample.TotalTimeNs,
		MemoryUsage: sample.VSZ,
		RSS:         sample.RSS,
		VSZ:         sample.VSZ,
		Timestamp:   now,
	}

	if exists && !state.lastSampleTime.IsZero() {
		timeDelta := now.Sub(state.lastSampleTime).Nanoseconds()
		cpuDelta := int64(sample.TotalTimeNs) - int64(state.lastTotalCPU)
		
		if timeDelta > 0 && cpuDelta > 0 {
			stats.CPUUsage = float64(cpuDelta) / float64(timeDelta) * 100.0 / float64(a.numCPUs)
		}
	}

	state.lastTotalCPU = sample.TotalTimeNs
	state.lastUserCPU = sample.UserTimeNs
	state.lastSystemCPU = sample.SystemTimeNs
	state.lastSampleTime = now
	state.currentSample = stats
}

func (a *Aggregator) ProcessStackEvent(event *models.StackEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()

	key := buildStackKey(event)
	a.stackSamples[key] += event.DurationNs
}

func (a *Aggregator) ProcessCPUCoreStats(core *models.CPUCoreStats) {
	a.mu.Lock()
	defer a.mu.Unlock()

	state, exists := a.cpuMap[core.CPU]
	if !exists {
		state = &cpuState{}
		a.cpuMap[core.CPU] = state
	}

	now := time.Now()
	totalTime := core.IdleTime + core.SystemTime
	busyTime := core.SystemTime

	if exists && !state.lastSampleTime.IsZero() {
		timeDelta := now.Sub(state.lastSampleTime).Nanoseconds()
		busyDelta := int64(busyTime) - int64(state.lastBusyTime)
		totalDelta := int64(totalTime) - int64(state.lastTotalTime)
		
		if totalDelta > 0 && busyDelta >= 0 {
			core.UsagePercent = float64(busyDelta) / float64(totalDelta) * 100.0
		}
	}

	state.lastTotalTime = totalTime
	state.lastBusyTime = busyTime
	state.lastSampleTime = now
	state.contextSwitches = core.ContextSwitches
}

func (a *Aggregator) Start(ctx context.Context) {
	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.aggregate()
		}
	}
}

func (a *Aggregator) aggregate() {
	a.mu.RLock()
	defer a.mu.RUnlock()

	now := time.Now()
	data := &models.AggregatedData{
		Timestamp: now,
	}

	var totalCPUUsage float64
	var totalMemory uint64
	var processCount int

	for _, state := range a.processMap {
		if state.currentSample == nil {
			continue
		}

		stats := *state.currentSample
		data.Processes = append(data.Processes, stats)
		data.TopProcesses = append(data.TopProcesses, stats)
		totalCPUUsage += stats.CPUUsage
		totalMemory += stats.RSS
		processCount++
	}

	if processCount > 0 {
		data.TotalCPUUsage = totalCPUUsage
	}
	data.TotalMemory = totalMemory

	sort.Slice(data.TopProcesses, func(i, j int) bool {
		return data.TopProcesses[i].CPUUsage > data.TopProcesses[j].CPUUsage
	})

	if len(data.TopProcesses) > 10 {
		data.TopProcesses = data.TopProcesses[:10]
	}

	for _, coreState := range a.cpuMap {
		core := models.CPUCoreStats{
			CPU:             0,
			UsagePercent:    0,
			IdleTime:        coreState.lastTotalTime - coreState.lastBusyTime,
			SystemTime:      coreState.lastBusyTime,
			ContextSwitches: coreState.contextSwitches,
			Timestamp:       now,
		}
		data.CPUCores = append(data.CPUCores, core)
	}

	if len(data.CPUCores) == 0 {
		for i := 0; i < a.numCPUs; i++ {
			core := models.CPUCoreStats{
				CPU:       uint32(i),
				Timestamp: now,
			}
			data.CPUCores = append(data.CPUCores, core)
		}
	}

	select {
	case a.aggregatedData <- data:
	default:
	}
}

func (a *Aggregator) GetAggregatedData() <-chan *models.AggregatedData {
	return a.aggregatedData
}

func (a *Aggregator) GetStackSamples() map[string]uint64 {
	a.mu.RLock()
	defer a.mu.RUnlock()

	samples := make(map[string]uint64, len(a.stackSamples))
	for k, v := range a.stackSamples {
		samples[k] = v
	}
	return samples
}

func (a *Aggregator) ClearStackSamples() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stackSamples = make(map[string]uint64)
}

func buildStackKey(event *models.StackEvent) string {
	key := make([]byte, 0, 256)
	
	key = append(key, event.Comm[:]...)
	key = append(key, '|')
	
	for i := 0; i < int(event.KernelStackLen) && i < models.MaxStackDepth; i++ {
		key = appendUint64(key, event.KernelStack[i])
		key = append(key, ',')
	}
	
	key = append(key, '|')
	
	for i := 0; i < int(event.UserStackLen) && i < models.MaxStackDepth; i++ {
		key = appendUint64(key, event.UserStack[i])
		key = append(key, ',')
	}
	
	return string(key)
}

func appendUint64(b []byte, v uint64) []byte {
	var buf [16]byte
	for i := 15; i >= 0; i-- {
		digit := v % 16
		if digit < 10 {
			buf[i] = byte('0' + digit)
		} else {
			buf[i] = byte('a' + digit - 10)
		}
		v /= 16
	}
	return append(b, buf[:]...)
}

func nullTerminatedString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}
