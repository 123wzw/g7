package ebpf

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/perf"
	"github.com/cilium/ebpf/ringbuf"

	"github.com/ebpf-profiler/profiler/backend/internal/models"
)

//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -target amd64 profiler ../../ebpf/profiler.bpf.c -- -I/usr/include -I../../ebpf

const (
	PerfBufferSize      = 64 * 1024 * 1024
	ChannelBufferSize   = 32768
	UserBufMaxSize      = 65536
)

type LostSamples struct {
	KernelStack   uint64
	KernelCPU     uint64
	KernelSyscall uint64
	KernelMem     uint64
	UserStack     uint64
	UserCPU       uint64
	UserSyscall   uint64
	UserMem       uint64
}

type Profiler struct {
	objs                *profilerObjects
	links               []link.Link
	perfEvents          []*perf.Reader
	stackEventReader    *perf.Reader
	cpuEventReader      *perf.Reader
	syscallEventReader  *perf.Reader
	memEventReader      *perf.Reader
	StackEvents         chan *models.StackEvent
	CPUEvents           chan *models.CPUSample
	SyscallEvents       chan *models.SyscallEvent
	MemEvents           chan *models.MemEvent
	Lost                LostSamples
	lostChan            chan LostSamples
	numCPUs             int
}

func NewProfiler() (*Profiler, error) {
	numCPUs := runtime.NumCPU()
	if numCPUs == 0 {
		numCPUs = 1
	}

	p := &Profiler{
		StackEvents:   make(chan *models.StackEvent, ChannelBufferSize),
		CPUEvents:     make(chan *models.CPUSample, ChannelBufferSize),
		SyscallEvents: make(chan *models.SyscallEvent, ChannelBufferSize),
		MemEvents:     make(chan *models.MemEvent, ChannelBufferSize),
		lostChan:      make(chan LostSamples, 16),
		numCPUs:       numCPUs,
	}

	if err := p.loadBPF(); err != nil {
		return nil, fmt.Errorf("failed to load BPF programs: %w", err)
	}

	if err := p.attachTracepoints(); err != nil {
		p.Close()
		return nil, fmt.Errorf("failed to attach tracepoints: %w", err)
	}

	if err := p.setupPerfEvents(); err != nil {
		p.Close()
		return nil, fmt.Errorf("failed to setup perf events: %w", err)
	}

	if err := p.setupEventReaders(); err != nil {
		p.Close()
		return nil, fmt.Errorf("failed to setup event readers: %w", err)
	}

	return p, nil
}

func (p *Profiler) loadBPF() error {
	spec, err := loadProfiler()
	if err != nil {
		return fmt.Errorf("loading BPF spec: %w", err)
	}

	p.objs = &profilerObjects{}
	if err := spec.LoadAndAssign(p.objs, nil); err != nil {
		return fmt.Errorf("loading BPF objects: %w", err)
	}

	return nil
}

func (p *Profiler) attachTracepoints() error {
	tp, err := link.Tracepoint("sched", "sched_switch", p.objs.SchedSwitchTrace, nil)
	if err != nil {
		return fmt.Errorf("attaching sched_switch: %w", err)
	}
	p.links = append(p.links, tp)

	tp, err = link.Tracepoint("raw_syscalls", "sys_enter", p.objs.SysEnterTrace, nil)
	if err != nil {
		return fmt.Errorf("attaching sys_enter: %w", err)
	}
	p.links = append(p.links, tp)

	tp, err = link.Tracepoint("raw_syscalls", "sys_exit", p.objs.SysExitTrace, nil)
	if err != nil {
		return fmt.Errorf("attaching sys_exit: %w", err)
	}
	p.links = append(p.links, tp)

	kp, err := link.Kprobe("__x64_sys_mmap", p.objs.MmapEnter, nil)
	if err == nil {
		p.links = append(p.links, kp)
	}

	kp, err = link.Kprobe("__x64_sys_munmap", p.objs.MunmapEnter, nil)
	if err == nil {
		p.links = append(p.links, kp)
	}

	kp, err = link.Kprobe("__x64_sys_brk", p.objs.BrkEnter, nil)
	if err == nil {
		p.links = append(p.links, kp)
	}

	return nil
}

func (p *Profiler) setupPerfEvents() error {
	for cpu := 0; cpu < p.numCPUs; cpu++ {
		pe, err := link.AttachPerfEvent(link.PerfEventOptions{
			Sample: &link.PerfEventSample{
				Type:   link.PerfEventTypeSoftware,
				Config: link.PerfEventSWCpuClock,
				CPU:    cpu,
				SamplePeriod: 1000000,
			},
			Program: p.objs.CpuSampleTrace,
		})
		if err != nil {
			log.Printf("Warning: failed to attach perf event on CPU %d: %v", cpu, err)
			continue
		}
		p.links = append(p.links, pe)
	}

	return nil
}

func (p *Profiler) setupEventReaders() error {
	var err error

	p.stackEventReader, err = perf.NewReader(p.objs.StackEvents, PerfBufferSize)
	if err != nil {
		return fmt.Errorf("creating stack event reader: %w", err)
	}

	p.cpuEventReader, err = perf.NewReader(p.objs.CpuEvents, PerfBufferSize)
	if err != nil {
		return fmt.Errorf("creating cpu event reader: %w", err)
	}

	p.syscallEventReader, err = perf.NewReader(p.objs.SyscallEvents, PerfBufferSize)
	if err != nil {
		return fmt.Errorf("creating syscall event reader: %w", err)
	}

	p.memEventReader, err = perf.NewReader(p.objs.MemEvents, PerfBufferSize)
	if err != nil {
		return fmt.Errorf("creating mem event reader: %w", err)
	}

	return nil
}

func (p *Profiler) Start(ctx context.Context) {
	go p.readStackEvents(ctx)
	go p.readCPUEvents(ctx)
	go p.readSyscallEvents(ctx)
	go p.readMemEvents(ctx)
	go p.lostCounterReporter(ctx)
}

func (p *Profiler) lostCounterReporter(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	var lastLost LostSamples
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			diff := LostSamples{
				KernelStack:   p.Lost.KernelStack - lastLost.KernelStack,
				KernelCPU:     p.Lost.KernelCPU - lastLost.KernelCPU,
				KernelSyscall: p.Lost.KernelSyscall - lastLost.KernelSyscall,
				KernelMem:     p.Lost.KernelMem - lastLost.KernelMem,
				UserStack:     p.Lost.UserStack - lastLost.UserStack,
				UserCPU:       p.Lost.UserCPU - lastLost.UserCPU,
				UserSyscall:   p.Lost.UserSyscall - lastLost.UserSyscall,
				UserMem:       p.Lost.UserMem - lastLost.UserMem,
			}
			total := diff.KernelStack + diff.KernelCPU + diff.KernelSyscall + diff.KernelMem +
				diff.UserStack + diff.UserCPU + diff.UserSyscall + diff.UserMem
			if total > 0 {
				select {
				case p.lostChan <- diff:
				default:
				}
			}
			lastLost = p.Lost
		}
	}
}

func (p *Profiler) sendStackEvent(event *models.StackEvent) {
	select {
	case p.StackEvents <- event:
	default:
		<-p.StackEvents
		p.StackEvents <- event
		p.Lost.UserStack++
	}
}

func (p *Profiler) sendCPUSample(sample *models.CPUSample) {
	select {
	case p.CPUEvents <- sample:
	default:
		<-p.CPUEvents
		p.CPUEvents <- sample
		p.Lost.UserCPU++
	}
}

func (p *Profiler) sendSyscallEvent(event *models.SyscallEvent) {
	select {
	case p.SyscallEvents <- event:
	default:
		<-p.SyscallEvents
		p.SyscallEvents <- event
		p.Lost.UserSyscall++
	}
}

func (p *Profiler) sendMemEvent(event *models.MemEvent) {
	select {
	case p.MemEvents <- event:
	default:
		<-p.MemEvents
		p.MemEvents <- event
		p.Lost.UserMem++
	}
}

func (p *Profiler) GetLostChan() <-chan LostSamples {
	return p.lostChan
}

func (p *Profiler) GetLostSamples() LostSamples {
	return p.Lost
}

func (p *Profiler) readStackEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			rec, err := p.stackEventReader.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				log.Printf("Error reading stack events: %v", err)
				continue
			}

			if rec.LostSamples > 0 {
				p.Lost.KernelStack += uint64(rec.LostSamples)
				log.Printf("Lost %d kernel stack events (total: %d)", rec.LostSamples, p.Lost.KernelStack)
			}

			if len(rec.RawSample) < int(unsafe.Sizeof(models.StackEvent{})) {
				continue
			}

			event := (*models.StackEvent)(unsafe.Pointer(&rec.RawSample[0]))
			p.sendStackEvent(event)
		}
	}
}

func (p *Profiler) readCPUEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			rec, err := p.cpuEventReader.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				log.Printf("Error reading CPU events: %v", err)
				continue
			}

			if rec.LostSamples > 0 {
				p.Lost.KernelCPU += uint64(rec.LostSamples)
				log.Printf("Lost %d kernel CPU events (total: %d)", rec.LostSamples, p.Lost.KernelCPU)
			}

			if len(rec.RawSample) < int(unsafe.Sizeof(models.CPUSample{})) {
				continue
			}

			sample := (*models.CPUSample)(unsafe.Pointer(&rec.RawSample[0]))
			p.sendCPUSample(sample)
		}
	}
}

func (p *Profiler) readSyscallEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			rec, err := p.syscallEventReader.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				log.Printf("Error reading syscall events: %v", err)
				continue
			}

			if rec.LostSamples > 0 {
				p.Lost.KernelSyscall += uint64(rec.LostSamples)
				log.Printf("Lost %d kernel syscall events (total: %d)", rec.LostSamples, p.Lost.KernelSyscall)
			}

			if len(rec.RawSample) < int(unsafe.Sizeof(models.SyscallEvent{})) {
				continue
			}

			event := (*models.SyscallEvent)(unsafe.Pointer(&rec.RawSample[0]))
			p.sendSyscallEvent(event)
		}
	}
}

func (p *Profiler) readMemEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			rec, err := p.memEventReader.Read()
			if err != nil {
				if errors.Is(err, ringbuf.ErrClosed) {
					return
				}
				log.Printf("Error reading mem events: %v", err)
				continue
			}

			if rec.LostSamples > 0 {
				p.Lost.KernelMem += uint64(rec.LostSamples)
				log.Printf("Lost %d kernel mem events (total: %d)", rec.LostSamples, p.Lost.KernelMem)
			}

			if len(rec.RawSample) < int(unsafe.Sizeof(models.MemEvent{})) {
				continue
			}

			event := (*models.MemEvent)(unsafe.Pointer(&rec.RawSample[0]))
			p.sendMemEvent(event)
		}
	}
}

func (p *Profiler) GetProcessInfo(tgid uint32) (*models.ProcessStats, error) {
	var info models.ProcessStats
	key := tgid

	var value struct {
		Comm          [16]byte
		TotalCpuTime  uint64
		UserCpuTime   uint64
		SysCpuTime    uint64
		TotalMemory   uint64
		RssMemory     uint64
		LastSchedIn   uint64
		CpuUsage      uint32
	}

	if err := p.objs.ProcessMap.Lookup(key, &value); err != nil {
		return nil, err
	}

	info.TGID = tgid
	info.Comm = nullTerminatedString(value.Comm[:])
	info.TotalCPU = value.TotalCpuTime
	info.UserCPU = value.UserCpuTime
	info.SystemCPU = value.SysCpuTime
	info.MemoryUsage = value.TotalMemory
	info.RSS = value.RssMemory
	info.VSZ = value.TotalMemory
	info.Timestamp = time.Now()

	return &info, nil
}

func (p *Profiler) GetAllProcesses() ([]models.ProcessStats, error) {
	var processes []models.ProcessStats
	var tgid uint32
	var value struct {
		Comm          [16]byte
		TotalCpuTime  uint64
		UserCpuTime   uint64
		SysCpuTime    uint64
		TotalMemory   uint64
		RssMemory     uint64
		LastSchedIn   uint64
		CpuUsage      uint32
	}

	iter := p.objs.ProcessMap.Iterate()
	for iter.Next(&tgid, &value) {
		process := models.ProcessStats{
			TGID:          tgid,
			Comm:          nullTerminatedString(value.Comm[:]),
			TotalCPU:      value.TotalCpuTime,
			UserCPU:       value.UserCpuTime,
			SystemCPU:     value.SysCpuTime,
			MemoryUsage:   value.TotalMemory,
			RSS:           value.RssMemory,
			VSZ:           value.TotalMemory,
			Timestamp:     time.Now(),
		}
		processes = append(processes, process)
	}

	return processes, iter.Err()
}

func (p *Profiler) GetCPUStats() ([]models.CPUCoreStats, error) {
	var stats []models.CPUCoreStats
	var cpu uint32
	var value struct {
		IdleTime        uint64
		BusyTime        uint64
		TotalTime       uint64
		ContextSwitches uint32
	}

	iter := p.objs.CpuMap.Iterate()
	for iter.Next(&cpu, &value) {
		var usage float64
		if value.TotalTime > 0 {
			usage = float64(value.BusyTime) / float64(value.TotalTime) * 100.0
		}

		core := models.CPUCoreStats{
			CPU:             cpu,
			UsagePercent:    usage,
			IdleTime:        value.IdleTime,
			SystemTime:      value.BusyTime,
			ContextSwitches: uint64(value.ContextSwitches),
			Timestamp:       time.Now(),
		}
		stats = append(stats, core)
	}

	return stats, iter.Err()
}

func (p *Profiler) Close() {
	for _, l := range p.links {
		l.Close()
	}
	if p.stackEventReader != nil {
		p.stackEventReader.Close()
	}
	if p.cpuEventReader != nil {
		p.cpuEventReader.Close()
	}
	if p.syscallEventReader != nil {
		p.syscallEventReader.Close()
	}
	if p.memEventReader != nil {
		p.memEventReader.Close()
	}
	if p.objs != nil {
		p.objs.Close()
	}
	close(p.StackEvents)
	close(p.CPUEvents)
	close(p.SyscallEvents)
	close(p.MemEvents)
	close(p.lostChan)
}

func loadProfiler() (*ebpf.CollectionSpec, error) {
	bpfPath := "../../ebpf/profiler.bpf.o"
	
	data, err := os.ReadFile(bpfPath)
	if err != nil {
		return nil, fmt.Errorf("reading BPF object: %w", err)
	}

	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parsing BPF object: %w", err)
	}

	return spec, nil
}

func nullTerminatedString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

type bytes = struct{}

func (bytes) NewReader(b []byte) *bytesReader {
	return &bytesReader{b: b}
}

type bytesReader struct {
	b []byte
	i int
}

func (r *bytesReader) Read(p []byte) (int, error) {
	if r.i >= len(r.b) {
		return 0, errors.New("EOF")
	}
	n := copy(p, r.b[r.i:])
	r.i += n
	return n, nil
}

func (r *bytesReader) ReadByte() (byte, error) {
	if r.i >= len(r.b) {
		return 0, errors.New("EOF")
	}
	b := r.b[r.i]
	r.i++
	return b, nil
}

func (r *bytesReader) ReadUint64() (uint64, error) {
	if r.i+8 > len(r.b) {
		return 0, errors.New("EOF")
	}
	v := binary.LittleEndian.Uint64(r.b[r.i:])
	r.i += 8
	return v, nil
}

func (r *bytesReader) ReadUint32() (uint32, error) {
	if r.i+4 > len(r.b) {
		return 0, errors.New("EOF")
	}
	v := binary.LittleEndian.Uint32(r.b[r.i:])
	r.i += 4
	return v, nil
}
