package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/ebpf-profiler/profiler/backend/internal/aggregator"
	"github.com/ebpf-profiler/profiler/backend/internal/anomaly"
	"github.com/ebpf-profiler/profiler/backend/internal/api"
	"github.com/ebpf-profiler/profiler/backend/internal/config"
	ebpfpkg "github.com/ebpf-profiler/profiler/backend/internal/ebpf"
	"github.com/ebpf-profiler/profiler/backend/internal/models"
	"github.com/ebpf-profiler/profiler/backend/internal/storage"
	"github.com/ebpf-profiler/profiler/backend/internal/websocket"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.Printf("Starting eBPF Profiler Server...")

	cfg := config.Load()
	numCPUs := runtime.NumCPU()
	log.Printf("Detected %d CPUs", numCPUs)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	store, err := storage.NewInfluxDBStore(cfg)
	if err != nil {
		log.Printf("Warning: Failed to connect to InfluxDB: %v", err)
		log.Println("Continuing without persistent storage...")
	} else {
		defer store.Close()
		log.Println("Connected to InfluxDB successfully")
	}

	agg := aggregator.NewAggregator(numCPUs, cfg.AggregateInterval)
	go agg.Start(ctx)
	log.Println("Aggregator started")

	wsServer := websocket.NewServer(cfg.MaxConnections)
	go wsServer.Start(ctx)
	log.Println("WebSocket server started")

	anomalyDetector := anomaly.NewDetector(100, 256, 0.02)
	anomalyDetector.Start()
	log.Println("Anomaly detector started")
	defer anomalyDetector.Stop()

	var profiler *ebpfpkg.Profiler
	profiler, err = ebpfpkg.NewProfiler()
	if err != nil {
		log.Printf("Warning: Failed to initialize eBPF profiler: %v", err)
		log.Println("Continuing without eBPF data collection (simulation mode)...")
	} else {
		defer profiler.Close()
		profiler.Start(ctx)
		log.Println("eBPF profiler started")

		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case sample := <-profiler.CPUEvents:
					agg.ProcessCPUSample(sample)
					if store != nil {
						ps := &models.ProcessStats{
							TGID:        sample.TGID,
							PID:         sample.PID,
							Comm:        nullTerminatedString(sample.Comm[:]),
							UserCPU:     sample.UserTimeNs,
							SystemCPU:   sample.SystemTimeNs,
							TotalCPU:    sample.TotalTimeNs,
							MemoryUsage: sample.VSZ,
							RSS:         sample.RSS,
							VSZ:         sample.VSZ,
							Timestamp:   time.Now(),
						}
						store.WriteProcessStats(ps)
					}
				case event := <-profiler.StackEvents:
					agg.ProcessStackEvent(event)
					anomalyDetector.ProcessStackEvent(event)
					select {
					case wsServer.GetStackEventChan() <- event:
					default:
					}
					if store != nil {
						store.WriteStackEvent(event)
					}
				case event := <-profiler.SyscallEvents:
					if store != nil {
						store.WriteSyscallEvent(event)
					}
				case event := <-profiler.MemEvents:
					if store != nil {
						store.WriteMemEvent(event)
					}
				}
			}
		}()

		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case data := <-agg.GetAggregatedData():
					select {
					case wsServer.GetAggregatedDataChan() <- data:
					default:
					}
					if store != nil {
						store.WriteAggregatedData(data)
					}
				}
			}
		}()

		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case lost := <-profiler.GetLostChan():
					mlost := &models.LostSamples{
						KernelStack:   lost.KernelStack,
						KernelCPU:     lost.KernelCPU,
						KernelSyscall: lost.KernelSyscall,
						KernelMem:     lost.KernelMem,
						UserStack:     lost.UserStack,
						UserCPU:       lost.UserCPU,
						UserSyscall:   lost.UserSyscall,
						UserMem:       lost.UserMem,
					}
					select {
					case wsServer.GetLostSamplesChan() <- mlost:
					default:
					}
				}
			}
		}()

		go func() {
			anomalySendChan := wsServer.GetAnomalyResultChan()
			for {
				select {
				case <-ctx.Done():
					return
				case anomaly := <-anomalyDetector.GetAnomalyChan():
					ma := &models.AnomalyResult{
						Timestamp:    anomaly.Timestamp,
						Anomalies:    make([]models.AnomalousStack, len(anomaly.Anomalies)),
						TotalStacks:  anomaly.TotalStacks,
						AnomalyCount: anomaly.AnomalyCount,
						Threshold:    anomaly.Threshold,
						ModelTrained: anomaly.ModelTrained,
					}
					for i, a := range anomaly.Anomalies {
						ma.Anomalies[i] = models.AnomalousStack{
							StackHash:   a.StackHash,
							Comm:        a.Comm,
							Score:       a.Score,
							DurationNs:  a.DurationNs,
							Count:       a.Count,
							Severity:    a.Severity,
							Description: a.Description,
							Path:        a.Path,
						}
					}
					select {
					case anomalySendChan <- ma:
					default:
						select {
						case <-anomalySendChan:
							anomalySendChan <- ma
						default:
						}
					}
					log.Printf("Anomaly detected: %d anomalous stacks out of %d total",
						anomaly.AnomalyCount, anomaly.TotalStacks)
				}
			}
		}()
	}

	if profiler == nil {
		go startSimulation(ctx, agg, wsServer, store)
	}

	handler := api.NewHandler(store)
	mux := http.NewServeMux()
	handler.SetupRoutes(mux, wsServer.HandleWebSocket)

	server := &http.Server{
		Addr:         cfg.WebSocketAddr,
		Handler:      withCORS(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("HTTP server listening on %s", cfg.WebSocketAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	log.Println("Received shutdown signal")

	shutdownCtx, shutdownCancel := context.WithTimeout(ctx, 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	log.Println("Shutdown complete")
}

func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		h.ServeHTTP(w, r)
	})
}

func startSimulation(ctx context.Context, agg *aggregator.Aggregator, wsServer *websocket.Server, store *storage.InfluxDBStore) {
	log.Println("Starting data simulation...")
	ticker := time.NewTicker(time.Second)
	lostTicker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	defer lostTicker.Stop()

	processes := []struct {
		tgid uint32
		pid  uint32
		comm string
	}{
		{1, 1, "systemd"},
		{100, 100, "nginx"},
		{200, 200, "node"},
		{300, 300, "postgres"},
		{400, 400, "redis"},
		{500, 500, "docker"},
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()

			for _, p := range processes {
				sample := &models.CPUSample{
					Timestamp:    uint64(now.UnixNano()),
					PID:          p.pid,
					TGID:         p.tgid,
					CPU:          uint32(int(p.tgid) % runtime.NumCPU()),
					UserTimeNs:   uint64(now.UnixNano() % 1000000000),
					SystemTimeNs: uint64(now.UnixNano()%500000000) + 100000000,
					TotalTimeNs:  uint64(now.UnixNano()%1500000000) + 200000000,
					VSZ:          1024 * 1024 * 1024,
					RSS:          256 * 1024 * 1024,
				}
				copy(sample.Comm[:], []byte(p.comm))
				agg.ProcessCPUSample(sample)
			}

			data := <-agg.GetAggregatedData()
			select {
			case wsServer.GetAggregatedDataChan() <- data:
			default:
			}

			if store != nil {
				store.WriteAggregatedData(data)
			}
		case <-lostTicker.C:
			lost := &models.LostSamples{
				KernelStack:   uint64(time.Now().UnixNano() % 10),
				KernelCPU:     uint64(time.Now().UnixNano() % 5),
				KernelSyscall: uint64(time.Now().UnixNano() % 3),
				KernelMem:     uint64(time.Now().UnixNano() % 2),
				UserStack:     uint64(time.Now().UnixNano() % 8),
				UserCPU:       uint64(time.Now().UnixNano() % 4),
				UserSyscall:   uint64(time.Now().UnixNano() % 2),
				UserMem:       uint64(time.Now().UnixNano() % 1),
			}
			if lost.Total() > 0 {
				select {
				case wsServer.GetLostSamplesChan() <- lost:
				default:
				}
				log.Printf("Simulated lost samples: total=%d, kernel_stack=%d, user_stack=%d",
					lost.Total(), lost.KernelStack, lost.UserStack)
			}
		}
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
