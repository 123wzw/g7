package storage

import (
	"context"
	"fmt"
	"time"

	influxdb2 "github.com/influxdata/influxdb-client-go/v2"
	"github.com/influxdata/influxdb-client-go/v2/api"
	"github.com/influxdata/influxdb-client-go/v2/api/write"

	"github.com/ebpf-profiler/profiler/backend/internal/config"
	"github.com/ebpf-profiler/profiler/backend/internal/models"
)

type InfluxDBStore struct {
	client   influxdb2.Client
	writeAPI api.WriteAPI
	queryAPI api.QueryAPI
	bucket   string
	org      string
}

func NewInfluxDBStore(cfg *config.Config) (*InfluxDBStore, error) {
	client := influxdb2.NewClient(cfg.InfluxDBURL, cfg.InfluxDBToken)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	health, err := client.Health(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to InfluxDB: %w", err)
	}

	if health.Status != "pass" {
		return nil, fmt.Errorf("influxDB is not healthy: %s", health.Status)
	}

	store := &InfluxDBStore{
		client:   client,
		writeAPI: client.WriteAPI(cfg.InfluxDBOrg, cfg.InfluxDBBucket),
		queryAPI: client.QueryAPI(cfg.InfluxDBOrg),
		bucket:   cfg.InfluxDBBucket,
		org:      cfg.InfluxDBOrg,
	}

	return store, nil
}

func (s *InfluxDBStore) WriteProcessStats(stats *models.ProcessStats) {
	p := influxdb2.NewPointWithMeasurement("process_stats").
		AddTag("tgid", fmt.Sprintf("%d", stats.TGID)).
		AddTag("pid", fmt.Sprintf("%d", stats.PID)).
		AddTag("comm", stats.Comm).
		AddField("cpu_usage", stats.CPUUsage).
		AddField("user_cpu_ns", stats.UserCPU).
		AddField("system_cpu_ns", stats.SystemCPU).
		AddField("total_cpu_ns", stats.TotalCPU).
		AddField("memory_usage_bytes", stats.MemoryUsage).
		AddField("rss_bytes", stats.RSS).
		AddField("vsz_bytes", stats.VSZ).
		SetTime(stats.Timestamp)

	s.writeAPI.WritePoint(p)
}

func (s *InfluxDBStore) WriteCPUCoreStats(stats *models.CPUCoreStats) {
	p := influxdb2.NewPointWithMeasurement("cpu_core_stats").
		AddTag("cpu", fmt.Sprintf("%d", stats.CPU)).
		AddField("usage_percent", stats.UsagePercent).
		AddField("user_time_ns", stats.UserTime).
		AddField("system_time_ns", stats.SystemTime).
		AddField("idle_time_ns", stats.IdleTime).
		AddField("context_switches", stats.ContextSwitches).
		SetTime(stats.Timestamp)

	s.writeAPI.WritePoint(p)
}

func (s *InfluxDBStore) WriteAggregatedData(data *models.AggregatedData) {
	for _, proc := range data.Processes {
		s.WriteProcessStats(&proc)
	}

	for _, core := range data.CPUCores {
		s.WriteCPUCoreStats(&core)
	}

	p := influxdb2.NewPointWithMeasurement("system_stats").
		AddField("total_cpu_usage", data.TotalCPUUsage).
		AddField("total_memory_bytes", data.TotalMemory).
		AddField("process_count", len(data.Processes)).
		SetTime(data.Timestamp)

	s.writeAPI.WritePoint(p)
}

func (s *InfluxDBStore) WriteStackEvent(event *models.StackEvent) {
	kernelStack := make([]byte, 0, event.KernelStackLen*8)
	for i := 0; i < int(event.KernelStackLen) && i < models.MaxStackDepth; i++ {
		kernelStack = appendUint64(kernelStack, event.KernelStack[i])
	}

	userStack := make([]byte, 0, event.UserStackLen*8)
	for i := 0; i < int(event.UserStackLen) && i < models.MaxStackDepth; i++ {
		userStack = appendUint64(userStack, event.UserStack[i])
	}

	p := influxdb2.NewPointWithMeasurement("stack_events").
		AddTag("tgid", fmt.Sprintf("%d", event.TGID)).
		AddTag("pid", fmt.Sprintf("%d", event.PID)).
		AddTag("comm", nullTerminatedString(event.Comm[:])).
		AddTag("event_type", fmt.Sprintf("%d", event.EventType)).
		AddTag("cpu", fmt.Sprintf("%d", event.CPU)).
		AddField("duration_ns", event.DurationNs).
		AddField("kernel_stack_len", event.KernelStackLen).
		AddField("user_stack_len", event.UserStackLen).
		AddField("kernel_stack", kernelStack).
		AddField("user_stack", userStack).
		SetTime(time.Unix(0, int64(event.Timestamp)))

	s.writeAPI.WritePoint(p)
}

func (s *InfluxDBStore) WriteSyscallEvent(event *models.SyscallEvent) {
	p := influxdb2.NewPointWithMeasurement("syscall_events").
		AddTag("tgid", fmt.Sprintf("%d", event.TGID)).
		AddTag("pid", fmt.Sprintf("%d", event.PID)).
		AddTag("comm", nullTerminatedString(event.Comm[:])).
		AddTag("syscall_nr", fmt.Sprintf("%d", event.SyscallNr)).
		AddTag("cpu", fmt.Sprintf("%d", event.CPU)).
		AddField("duration_ns", event.DurationNs).
		AddField("ret", event.Ret).
		SetTime(time.Unix(0, int64(event.Timestamp)))

	s.writeAPI.WritePoint(p)
}

func (s *InfluxDBStore) WriteMemEvent(event *models.MemEvent) {
	p := influxdb2.NewPointWithMeasurement("mem_events").
		AddTag("tgid", fmt.Sprintf("%d", event.TGID)).
		AddTag("pid", fmt.Sprintf("%d", event.PID)).
		AddTag("comm", nullTerminatedString(event.Comm[:])).
		AddTag("event_type", fmt.Sprintf("%d", event.EventType)).
		AddTag("cpu", fmt.Sprintf("%d", event.CPU)).
		AddField("addr", event.Addr).
		AddField("size", event.Size).
		SetTime(time.Unix(0, int64(event.Timestamp)))

	s.writeAPI.WritePoint(p)
}

func (s *InfluxDBStore) QueryProcessStats(ctx context.Context, start, end time.Time, interval string) ([]models.ProcessStats, error) {
	flux := fmt.Sprintf(`
		from(bucket: "%s")
			|> range(start: %s, stop: %s)
			|> filter(fn: (r) => r._measurement == "process_stats")
			|> aggregateWindow(every: %s, fn: mean, createEmpty: false)
			|> yield(name: "mean")
	`, s.bucket, start.Format(time.RFC3339), end.Format(time.RFC3339), interval)

	result, err := s.queryAPI.Query(ctx, flux)
	if err != nil {
		return nil, err
	}
	defer result.Close()

	var stats []models.ProcessStats
	for result.Next() {
		record := result.Record()
		stat := models.ProcessStats{
			Timestamp: record.Time(),
		}
		
		if tgid, ok := record.ValueByKey("tgid").(string); ok {
			fmt.Sscanf(tgid, "%d", &stat.TGID)
		}
		if pid, ok := record.ValueByKey("pid").(string); ok {
			fmt.Sscanf(pid, "%d", &stat.PID)
		}
		if comm, ok := record.ValueByKey("comm").(string); ok {
			stat.Comm = comm
		}
		if cpuUsage, ok := record.Value().(float64); ok {
			stat.CPUUsage = cpuUsage
		}

		stats = append(stats, stat)
	}

	return stats, result.Err()
}

func (s *InfluxDBStore) QueryCPUCoreStats(ctx context.Context, start, end time.Time, interval string) ([]models.CPUCoreStats, error) {
	flux := fmt.Sprintf(`
		from(bucket: "%s")
			|> range(start: %s, stop: %s)
			|> filter(fn: (r) => r._measurement == "cpu_core_stats")
			|> aggregateWindow(every: %s, fn: mean, createEmpty: false)
			|> yield(name: "mean")
	`, s.bucket, start.Format(time.RFC3339), end.Format(time.RFC3339), interval)

	result, err := s.queryAPI.Query(ctx, flux)
	if err != nil {
		return nil, err
	}
	defer result.Close()

	var stats []models.CPUCoreStats
	for result.Next() {
		record := result.Record()
		stat := models.CPUCoreStats{
			Timestamp: record.Time(),
		}
		
		if cpu, ok := record.ValueByKey("cpu").(string); ok {
			fmt.Sscanf(cpu, "%d", &stat.CPU)
		}
		if usage, ok := record.Value().(float64); ok {
			stat.UsagePercent = usage
		}

		stats = append(stats, stat)
	}

	return stats, result.Err()
}

func (s *InfluxDBStore) QueryAggregatedData(ctx context.Context, start, end time.Time, interval string) ([]*models.AggregatedData, error) {
	processStats, err := s.QueryProcessStats(ctx, start, end, interval)
	if err != nil {
		return nil, err
	}

	cpuStats, err := s.QueryCPUCoreStats(ctx, start, end, interval)
	if err != nil {
		return nil, err
	}

	dataMap := make(map[time.Time]*models.AggregatedData)

	for _, ps := range processStats {
		timestamp := ps.Timestamp.Truncate(time.Minute)
		if _, ok := dataMap[timestamp]; !ok {
			dataMap[timestamp] = &models.AggregatedData{Timestamp: timestamp}
		}
		dataMap[timestamp].Processes = append(dataMap[timestamp].Processes, ps)
		dataMap[timestamp].TotalCPUUsage += ps.CPUUsage
		dataMap[timestamp].TotalMemory += ps.RSS
	}

	for _, cs := range cpuStats {
		timestamp := cs.Timestamp.Truncate(time.Minute)
		if _, ok := dataMap[timestamp]; !ok {
			dataMap[timestamp] = &models.AggregatedData{Timestamp: timestamp}
		}
		dataMap[timestamp].CPUCores = append(dataMap[timestamp].CPUCores, cs)
	}

	var result []*models.AggregatedData
	for _, data := range dataMap {
		if len(data.TopProcesses) > 10 {
			data.TopProcesses = data.TopProcesses[:10]
		}
		result = append(result, data)
	}

	return result, nil
}

func (s *InfluxDBStore) QueryHeatmapData(ctx context.Context, start, end time.Time, interval string) ([]models.HeatmapData, error) {
	flux := fmt.Sprintf(`
		from(bucket: "%s")
			|> range(start: %s, stop: %s)
			|> filter(fn: (r) => r._measurement == "cpu_core_stats" and r._field == "usage_percent")
			|> aggregateWindow(every: %s, fn: mean, createEmpty: false)
			|> yield(name: "mean")
	`, s.bucket, start.Format(time.RFC3339), end.Format(time.RFC3339), interval)

	result, err := s.queryAPI.Query(ctx, flux)
	if err != nil {
		return nil, err
	}
	defer result.Close()

	var data []models.HeatmapData
	for result.Next() {
		record := result.Record()
		point := models.HeatmapData{
			Time: record.Time(),
		}
		
		if cpu, ok := record.ValueByKey("cpu").(string); ok {
			fmt.Sscanf(cpu, "%d", &point.CPU)
		}
		if load, ok := record.Value().(float64); ok {
			point.Load = load
		}

		data = append(data, point)
	}

	return data, result.Err()
}

func (s *InfluxDBStore) Flush() {
	s.writeAPI.Flush()
}

func (s *InfluxDBStore) Close() {
	s.Flush()
	s.client.Close()
}

func appendUint64(b []byte, v uint64) []byte {
	var buf [8]byte
	buf[0] = byte(v)
	buf[1] = byte(v >> 8)
	buf[2] = byte(v >> 16)
	buf[3] = byte(v >> 24)
	buf[4] = byte(v >> 32)
	buf[5] = byte(v >> 40)
	buf[6] = byte(v >> 48)
	buf[7] = byte(v >> 56)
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
