// Package observability exposes private process readiness and runtime metrics.
// Network isolation is the authority for these endpoints; they do not use a
// FoodShop user session and must not be routed by the public reverse proxy.
package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const readinessTimeout = 1500 * time.Millisecond

// Pool is the part of pgxpool.Pool needed by the private infrastructure
// handlers. The production server injects its existing shared pool.
type Pool interface {
	Ping(context.Context) error
	Stat() *pgxpool.Stat
}

type postgresPoolMetrics struct {
	// Gauges are the instantaneous values in the pgxpool.Stat snapshot.
	MaxConns          int32 `json:"max_conns"`
	TotalConns        int32 `json:"total_conns"`
	AcquiredConns     int32 `json:"acquired_conns"`
	IdleConns         int32 `json:"idle_conns"`
	ConstructingConns int32 `json:"constructing_conns"`
	// The remaining values are cumulative counters since pool creation.
	// AcquireDurationNS is a total duration, not an instantaneous latency.
	AcquireCount            int64 `json:"acquire_count"`
	AcquireDurationNS       int64 `json:"acquire_duration_nanoseconds"`
	EmptyAcquireCount       int64 `json:"empty_acquire_count"`
	CanceledAcquireCount    int64 `json:"canceled_acquire_count"`
	NewConnsCount           int64 `json:"new_conns_count"`
	MaxLifetimeDestroyCount int64 `json:"max_lifetime_destroy_count"`
	MaxIdleDestroyCount     int64 `json:"max_idle_destroy_count"`
}

type goRuntimeMetrics struct {
	Goroutines     int    `json:"goroutines"`
	HeapAllocBytes uint64 `json:"heap_alloc_bytes"`
	HeapInuseBytes uint64 `json:"heap_inuse_bytes"`
	GCCycles       uint32 `json:"gc_cycles"`
}

type runtimeMetricsResponse struct {
	PostgresPool postgresPoolMetrics `json:"postgres_pool"`
	Go           goRuntimeMetrics    `json:"go"`
	HTTP         httpMetricsSnapshot `json:"http"`
}

type readinessResponse struct {
	Status string `json:"status"`
}

// Handler serves private infrastructure observations without mutable global
// state. pool.Stat returns a snapshot and runtime.ReadMemStats is concurrency-safe.
type Handler struct {
	ping           func(context.Context) error
	poolMetrics    func() postgresPoolMetrics
	runtimeMetrics func() goRuntimeMetrics
	httpMetrics    func() httpMetricsSnapshot
	readyTimeout   time.Duration
}

func NewHandler(pool Pool, traffic ...*HTTPMetrics) *Handler {
	httpSnapshot := func() httpMetricsSnapshot { return httpMetricsSnapshot{Routes: []httpRouteSnapshot{}} }
	if len(traffic) > 0 && traffic[0] != nil {
		httpSnapshot = traffic[0].snapshot
	}
	return newHandler(
		pool.Ping,
		func() postgresPoolMetrics { return metricsFromPoolStat(pool.Stat()) },
		readRuntimeMetrics,
		httpSnapshot,
		readinessTimeout,
	)
}

func newHandler(
	ping func(context.Context) error,
	poolMetrics func() postgresPoolMetrics,
	runtimeMetrics func() goRuntimeMetrics,
	httpMetrics func() httpMetricsSnapshot,
	timeout time.Duration,
) *Handler {
	return &Handler{ping: ping, poolMetrics: poolMetrics, runtimeMetrics: runtimeMetrics, httpMetrics: httpMetrics, readyTimeout: timeout}
}

// Ready checks that PostgreSQL can be reached within a deliberately short
// deadline. Database errors remain private and never enter the response.
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.readyTimeout)
	defer cancel()
	if err := h.ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, readinessResponse{Status: "not_ready"})
		return
	}
	writeJSON(w, http.StatusOK, readinessResponse{Status: "ready"})
}

// Metrics returns only pool and Go runtime measurements needed by the future
// benchmark. It performs no SQL query and does not expose application data.
func (h *Handler) Metrics(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, runtimeMetricsResponse{PostgresPool: h.poolMetrics(), Go: h.runtimeMetrics(), HTTP: h.httpMetrics()})
}

func metricsFromPoolStat(stat *pgxpool.Stat) postgresPoolMetrics {
	return postgresPoolMetrics{
		MaxConns:                stat.MaxConns(),
		TotalConns:              stat.TotalConns(),
		AcquiredConns:           stat.AcquiredConns(),
		IdleConns:               stat.IdleConns(),
		ConstructingConns:       stat.ConstructingConns(),
		AcquireCount:            stat.AcquireCount(),
		AcquireDurationNS:       stat.AcquireDuration().Nanoseconds(),
		EmptyAcquireCount:       stat.EmptyAcquireCount(),
		CanceledAcquireCount:    stat.CanceledAcquireCount(),
		NewConnsCount:           stat.NewConnsCount(),
		MaxLifetimeDestroyCount: stat.MaxLifetimeDestroyCount(),
		MaxIdleDestroyCount:     stat.MaxIdleDestroyCount(),
	}
}

func readRuntimeMetrics() goRuntimeMetrics {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return goRuntimeMetrics{
		Goroutines:     runtime.NumGoroutine(),
		HeapAllocBytes: stats.HeapAlloc,
		HeapInuseBytes: stats.HeapInuse,
		GCCycles:       stats.NumGC,
	}
}

func writeJSON(w http.ResponseWriter, status int, response any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}
