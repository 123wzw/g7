package models

import "time"

const (
	MaxStackDepth    = 64
	TaskCommLen      = 16
	EventSchedSwitch = 1
	EventSyscallExit = 4
	EventMemAlloc    = 5
	EventMemFree     = 6
	EventCPUSample   = 7
)

type StackEvent struct {
	Timestamp      uint64
	PID            uint32
	TGID           uint32
	CPU            uint32
	EventType      uint32
	DurationNs     uint64
	Count          uint64
	Comm           [16]byte
	KernelStackLen uint32
	UserStackLen   uint32
	KernelStack    [64]uint64
	UserStack      [64]uint64
}

type CPUSample struct {
	Timestamp    uint64
	PID          uint32
	TGID         uint32
	CPU          uint32
	UserTimeNs   uint64
	SystemTimeNs uint64
	TotalTimeNs  uint64
	VSZ          uint64
	RSS          uint64
	Comm         [16]byte
}

type SyscallEvent struct {
	Timestamp   uint64
	PID         uint32
	TGID        uint32
	CPU         uint32
	SyscallNr   uint32
	DurationNs  uint64
	Args        [6]uint64
	Ret         uint64
	Comm        [16]byte
}

type MemEvent struct {
	Timestamp uint64
	PID       uint32
	TGID      uint32
	CPU       uint32
	Addr      uint64
	Size      uint64
	EventType uint32
	Comm      [16]byte
}

type ProcessStats struct {
	TGID          uint32    `json:"tgid"`
	PID           uint32    `json:"pid"`
	Comm          string    `json:"comm"`
	CPUUsage      float64   `json:"cpu_usage"`
	UserCPU       uint64    `json:"user_cpu_ns"`
	SystemCPU     uint64    `json:"system_cpu_ns"`
	TotalCPU      uint64    `json:"total_cpu_ns"`
	MemoryUsage   uint64    `json:"memory_usage_bytes"`
	RSS           uint64    `json:"rss_bytes"`
	VSZ           uint64    `json:"vsz_bytes"`
	Timestamp     time.Time `json:"timestamp"`
}

type CPUCoreStats struct {
	CPU            uint32    `json:"cpu"`
	UsagePercent   float64   `json:"usage_percent"`
	UserTime       uint64    `json:"user_time_ns"`
	SystemTime     uint64    `json:"system_time_ns"`
	IdleTime       uint64    `json:"idle_time_ns"`
	ContextSwitches uint64   `json:"context_switches"`
	Timestamp      time.Time `json:"timestamp"`
}

type StackFrame struct {
	Address uint64 `json:"address"`
	Symbol  string `json:"symbol,omitempty"`
}

type FlameGraphNode struct {
	Name         string             `json:"name"`
	Value        uint64             `json:"value"`
	Children     []*FlameGraphNode `json:"children,omitempty"`
	IsAnomaly    bool              `json:"is_anomaly,omitempty"`
	AnomalyScore float64           `json:"anomaly_score,omitempty"`
	Severity     string            `json:"severity,omitempty"`
}

type HeatmapData struct {
	CPU      uint32    `json:"cpu"`
	Time     time.Time `json:"time"`
	Load     float64   `json:"load"`
}

type AggregatedData struct {
	Timestamp     time.Time       `json:"timestamp"`
	Processes     []ProcessStats  `json:"processes"`
	CPUCores      []CPUCoreStats  `json:"cpu_cores"`
	TopProcesses  []ProcessStats  `json:"top_processes"`
	TotalCPUUsage float64         `json:"total_cpu_usage"`
	TotalMemory   uint64          `json:"total_memory_bytes"`
}

type WSMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type TimeRangeQuery struct {
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Interval string    `json:"interval"`
}

type LostSamples struct {
	KernelStack   uint64 `json:"kernel_stack"`
	KernelCPU     uint64 `json:"kernel_cpu"`
	KernelSyscall uint64 `json:"kernel_syscall"`
	KernelMem     uint64 `json:"kernel_mem"`
	UserStack     uint64 `json:"user_stack"`
	UserCPU       uint64 `json:"user_cpu"`
	UserSyscall   uint64 `json:"user_syscall"`
	UserMem       uint64 `json:"user_mem"`
}

func (l *LostSamples) Total() uint64 {
	return l.KernelStack + l.KernelCPU + l.KernelSyscall + l.KernelMem +
		l.UserStack + l.UserCPU + l.UserSyscall + l.UserMem
}

type AnomalousStack struct {
	StackHash    string   `json:"stack_hash"`
	Comm         string   `json:"comm"`
	Score        float64  `json:"score"`
	DurationNs   uint64   `json:"duration_ns"`
	Count        uint64   `json:"count"`
	Severity     string   `json:"severity"`
	Description  string   `json:"description"`
	Path         []uint64 `json:"path,omitempty"`
}

type AnomalyResult struct {
	Timestamp     time.Time       `json:"timestamp"`
	Anomalies     []AnomalousStack `json:"anomalies"`
	TotalStacks   int             `json:"total_stacks"`
	AnomalyCount  int             `json:"anomaly_count"`
	Threshold     float64         `json:"threshold"`
	ModelTrained  bool            `json:"model_trained"`
}

type ReplayControl struct {
	Action    string    `json:"action"`
	Speed     float64   `json:"speed"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
}
