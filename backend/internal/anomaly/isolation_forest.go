package anomaly

import (
	"math"
	"math/rand"
	"sync"
)

const (
	DefaultNumTrees      = 100
	DefaultSampleSize    = 256
	DefaultMaxDepth      = 10
	DefaultContamination = 0.01
)

type FeatureVector []float64

type IsolationForest struct {
	trees         []*IsolationTree
	numTrees      int
	sampleSize    int
	maxDepth      int
	contamination float64
	threshold     float64
	mu            sync.RWMutex
	trained       bool
}

type IsolationTree struct {
	root         *Node
	sampleSize   int
	heightLimit  int
}

type Node struct {
	leftChild    *Node
	rightChild   *Node
	splitAttr    int
	splitValue   float64
	size         int
	isLeaf       bool
}

type TreePath struct {
	AnomalyScore float64
	PathLength   float64
}

func NewIsolationForest(numTrees, sampleSize int, contamination float64) *IsolationForest {
	if numTrees <= 0 {
		numTrees = DefaultNumTrees
	}
	if sampleSize <= 0 {
		sampleSize = DefaultSampleSize
	}
	if contamination <= 0 || contamination >= 1 {
		contamination = DefaultContamination
	}

	return &IsolationForest{
		numTrees:      numTrees,
		sampleSize:    sampleSize,
		maxDepth:      int(math.Ceil(math.Log2(float64(sampleSize)))),
		contamination: contamination,
		trees:         make([]*IsolationTree, numTrees),
	}
}

func (f *IsolationForest) Train(data []FeatureVector) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(data) == 0 {
		return
	}

	sampleSize := f.sampleSize
	if len(data) < sampleSize {
		sampleSize = len(data)
	}

	for i := 0; i < f.numTrees; i++ {
		sample := bootstrapSample(data, sampleSize)
		f.trees[i] = buildTree(sample, 0, f.maxDepth)
	}

	scores := make([]float64, len(data))
	for i, vec := range data {
		scores[i] = f.computeScore(vec)
	}

	f.threshold = calculateThreshold(scores, f.contamination)
	f.trained = true
}

func (f *IsolationForest) Detect(vec FeatureVector) TreePath {
	f.mu.RLock()
	defer f.mu.RUnlock()

	if !f.trained || len(f.trees) == 0 {
		return TreePath{AnomalyScore: 0, PathLength: 0}
	}

	score := f.computeScore(vec)
	return TreePath{
		AnomalyScore: score,
		PathLength:   score * float64(f.maxDepth),
	}
}

func (f *IsolationForest) IsAnomaly(score float64) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.trained && score > f.threshold
}

func (f *IsolationForest) GetThreshold() float64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.threshold
}

func (f *IsolationForest) IsTrained() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.trained
}

func (f *IsolationForest) computeScore(vec FeatureVector) float64 {
	var totalPathLength float64
	for _, tree := range f.trees {
		if tree != nil {
			totalPathLength += pathLength(vec, tree.root, 0)
		}
	}

	avgPathLength := totalPathLength / float64(len(f.trees))
	expectedPath := averagePathLength(float64(f.sampleSize))

	if expectedPath == 0 {
		return 0
	}

	return math.Pow(2, -avgPathLength/expectedPath)
}

func buildTree(data []FeatureVector, currentDepth, maxDepth int) *IsolationTree {
	tree := &IsolationTree{
		sampleSize:  len(data),
		heightLimit: maxDepth,
	}
	tree.root = buildNode(data, currentDepth, maxDepth)
	return tree
}

func buildNode(data []FeatureVector, currentDepth, maxDepth int) *Node {
	if currentDepth >= maxDepth || len(data) <= 1 || allSame(data) {
		return &Node{
			size:   len(data),
			isLeaf: true,
		}
	}

	numFeatures := len(data[0])
	splitAttr := rand.Intn(numFeatures)

	minVal, maxVal := getMinMax(data, splitAttr)
	if minVal == maxVal {
		return &Node{
			size:   len(data),
			isLeaf: true,
		}
	}

	splitValue := minVal + rand.Float64()*(maxVal-minVal)

	var leftData, rightData []FeatureVector
	for _, vec := range data {
		if vec[splitAttr] < splitValue {
			leftData = append(leftData, vec)
		} else {
			rightData = append(rightData, vec)
		}
	}

	if len(leftData) == 0 || len(rightData) == 0 {
		return &Node{
			size:   len(data),
			isLeaf: true,
		}
	}

	return &Node{
		leftChild:  buildNode(leftData, currentDepth+1, maxDepth),
		rightChild: buildNode(rightData, currentDepth+1, maxDepth),
		splitAttr:  splitAttr,
		splitValue: splitValue,
		size:       len(data),
		isLeaf:     false,
	}
}

func pathLength(vec FeatureVector, node *Node, currentHeight int) float64 {
	if node == nil {
		return float64(currentHeight)
	}

	if node.isLeaf || node.leftChild == nil && node.rightChild == nil {
		return float64(currentHeight) + averagePathLength(float64(node.size))
	}

	if vec[node.splitAttr] < node.splitValue {
		return pathLength(vec, node.leftChild, currentHeight+1)
	}
	return pathLength(vec, node.rightChild, currentHeight+1)
}

func averagePathLength(n float64) float64 {
	if n <= 1 {
		return 0
	}
	return 2*(math.Log(n-1)+0.5772156649) - 2*(n-1)/n
}

func bootstrapSample(data []FeatureVector, sampleSize int) []FeatureVector {
	sample := make([]FeatureVector, sampleSize)
	for i := 0; i < sampleSize; i++ {
		idx := rand.Intn(len(data))
		sample[i] = data[idx]
	}
	return sample
}

func getMinMax(data []FeatureVector, attr int) (float64, float64) {
	minVal := math.Inf(1)
	maxVal := math.Inf(-1)
	for _, vec := range data {
		if vec[attr] < minVal {
			minVal = vec[attr]
		}
		if vec[attr] > maxVal {
			maxVal = vec[attr]
		}
	}
	return minVal, maxVal
}

func allSame(data []FeatureVector) bool {
	if len(data) <= 1 {
		return true
	}
	first := data[0]
	for i := 1; i < len(data); i++ {
		if len(first) != len(data[i]) {
			return false
		}
		for j := range first {
			if first[j] != data[i][j] {
				return false
			}
		}
	}
	return true
}

func calculateThreshold(scores []float64, contamination float64) float64 {
	if len(scores) == 0 {
		return 0.5
	}

	sorted := make([]float64, len(scores))
	copy(sorted, scores)

	for i := 1; i < len(sorted); i++ {
		key := sorted[i]
		j := i - 1
		for j >= 0 && sorted[j] > key {
			sorted[j+1] = sorted[j]
			j--
		}
		sorted[j+1] = key
	}

	idx := int(float64(len(sorted)) * (1 - contamination))
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	if idx < 0 {
		idx = 0
	}

	return sorted[idx]
}
