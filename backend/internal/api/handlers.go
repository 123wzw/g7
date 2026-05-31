package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/ebpf-profiler/profiler/backend/internal/models"
	"github.com/ebpf-profiler/profiler/backend/internal/storage"
)

type Handler struct {
	store *storage.InfluxDBStore
}

func NewHandler(store *storage.InfluxDBStore) *Handler {
	return &Handler{store: store}
}

func (h *Handler) SetupRoutes(mux *http.ServeMux, wsHandler http.HandlerFunc) {
	mux.HandleFunc("/ws", wsHandler)
	mux.HandleFunc("/api/health", h.HealthCheck)
	mux.HandleFunc("/api/processes", h.GetProcesses)
	mux.HandleFunc("/api/cpu-cores", h.GetCPUCores)
	mux.HandleFunc("/api/historical", h.GetHistoricalData)
	mux.HandleFunc("/api/heatmap", h.GetHeatmapData)
	mux.HandleFunc("/api/stack-samples", h.GetStackSamples)
	mux.HandleFunc("/api/replay", h.ReplayControl)
}

func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func (h *Handler) GetProcesses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	start, end, interval := h.parseTimeRange(r)

	ctx := r.Context()
	stats, err := h.store.QueryProcessStats(ctx, start, end, interval)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (h *Handler) GetCPUCores(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	start, end, interval := h.parseTimeRange(r)

	ctx := r.Context()
	stats, err := h.store.QueryCPUCoreStats(ctx, start, end, interval)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (h *Handler) GetHistoricalData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	start, end, interval := h.parseTimeRange(r)

	ctx := r.Context()
	data, err := h.store.QueryAggregatedData(ctx, start, end, interval)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (h *Handler) GetHeatmapData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	start, end, interval := h.parseTimeRange(r)

	ctx := r.Context()
	data, err := h.store.QueryHeatmapData(ctx, start, end, interval)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (h *Handler) GetStackSamples(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	start, end, _ := h.parseTimeRange(r)

	fluxQuery := `
		from(bucket: "profiler_data")
			|> range(start: ` + start.Format(time.RFC3339) + `, stop: ` + end.Format(time.RFC3339) + `)
			|> filter(fn: (r) => r._measurement == "stack_events")
			|> limit(n: 1000)
	`

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"query": fluxQuery,
		"note":  "Raw stack events stored in InfluxDB, use query API for details",
	})
}

func (h *Handler) ReplayControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var control models.ReplayControl
	if err := json.NewDecoder(r.Body).Decode(&control); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	switch control.Action {
	case "start":
		if control.StartTime.IsZero() {
			control.StartTime = time.Now().Add(-1 * time.Hour)
		}
		if control.EndTime.IsZero() {
			control.EndTime = time.Now()
		}
		if control.Speed <= 0 {
			control.Speed = 1.0
		}

		go h.streamReplayData(control)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "started",
			"control": control,
		})

	case "stop":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "stopped",
		})

	case "pause":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "paused",
		})

	case "resume":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "resumed",
		})

	default:
		http.Error(w, "Invalid action", http.StatusBadRequest)
	}
}

func (h *Handler) streamReplayData(control models.ReplayControl) {
	ctx := control.StartTime
	speedFactor := control.Speed

	interval := time.Second
	ticker := time.NewTicker(time.Duration(float64(interval) / speedFactor))
	defer ticker.Stop()

	for ctx.Before(control.EndTime) {
		<-ticker.C
		ctx = ctx.Add(interval)
	}
}

func (h *Handler) parseTimeRange(r *http.Request) (start, end time.Time, interval string) {
	now := time.Now()
	end = now
	start = now.Add(-1 * time.Hour)
	interval = "1m"

	if startStr := r.URL.Query().Get("start"); startStr != "" {
		if parsed, err := time.Parse(time.RFC3339, startStr); err == nil {
			start = parsed
		}
	}

	if endStr := r.URL.Query().Get("end"); endStr != "" {
		if parsed, err := time.Parse(time.RFC3339, endStr); err == nil {
			end = parsed
		}
	}

	if hoursStr := r.URL.Query().Get("hours"); hoursStr != "" {
		if hours, err := strconv.Atoi(hoursStr); err == nil && hours > 0 {
			start = now.Add(-time.Duration(hours) * time.Hour)
		}
	}

	if intervalStr := r.URL.Query().Get("interval"); intervalStr != "" {
		interval = intervalStr
	}

	return start, end, interval
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}
