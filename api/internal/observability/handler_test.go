package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReady(t *testing.T) {
	privateDetail := "postgres://private-host/secret?password=do-not-expose"
	tests := []struct {
		name       string
		ping       func(context.Context) error
		timeout    time.Duration
		wantStatus int
		wantBody   string
	}{
		{name: "database disponible", ping: func(context.Context) error { return nil }, timeout: time.Second, wantStatus: http.StatusOK, wantBody: `{"status":"ready"}` + "\n"},
		{name: "erreur neutre", ping: func(context.Context) error { return errors.New(privateDetail) }, timeout: time.Second, wantStatus: http.StatusServiceUnavailable, wantBody: `{"status":"not_ready"}` + "\n"},
		{name: "timeout", ping: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, timeout: 10 * time.Millisecond, wantStatus: http.StatusServiceUnavailable, wantBody: `{"status":"not_ready"}` + "\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHandler(tc.ping, func() postgresPoolMetrics { return postgresPoolMetrics{} }, func() goRuntimeMetrics { return goRuntimeMetrics{} }, func() httpMetricsSnapshot { return httpMetricsSnapshot{Routes: []httpRouteSnapshot{}} }, tc.timeout)
			w := httptest.NewRecorder()
			h.Ready(w, httptest.NewRequest(http.MethodGet, "/ready", nil))
			if w.Code != tc.wantStatus || w.Body.String() != tc.wantBody {
				t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
			}
			if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("headers=%v", w.Header())
			}
			if strings.Contains(w.Body.String(), privateDetail) {
				t.Fatal("database error exposed")
			}
		})
	}
}

func TestMetricsStableJSON(t *testing.T) {
	h := newHandler(
		func(context.Context) error { return nil },
		func() postgresPoolMetrics {
			return postgresPoolMetrics{MaxConns: 4, TotalConns: 3, AcquiredConns: 2, IdleConns: 1, AcquireCount: 17, AcquireDurationNS: 123456, EmptyAcquireCount: 5, CanceledAcquireCount: 2, NewConnsCount: 8, MaxLifetimeDestroyCount: 3, MaxIdleDestroyCount: 4}
		},
		func() goRuntimeMetrics {
			return goRuntimeMetrics{Goroutines: 12, HeapAllocBytes: 1024, HeapInuseBytes: 2048, GCCycles: 7}
		},
		func() httpMetricsSnapshot { return httpMetricsSnapshot{Routes: []httpRouteSnapshot{}} },
		time.Second,
	)
	w := httptest.NewRecorder()
	h.Metrics(w, httptest.NewRequest(http.MethodGet, "/metrics/runtime", nil))
	want := `{"postgres_pool":{"max_conns":4,"total_conns":3,"acquired_conns":2,"idle_conns":1,"constructing_conns":0,"acquire_count":17,"acquire_duration_nanoseconds":123456,"empty_acquire_count":5,"canceled_acquire_count":2,"new_conns_count":8,"max_lifetime_destroy_count":3,"max_idle_destroy_count":4},"go":{"goroutines":12,"heap_alloc_bytes":1024,"heap_inuse_bytes":2048,"gc_cycles":7},"http":{"in_flight":0,"requests_total":0,"response_bytes_total":0,"routes":[]}}` + "\n"
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
	if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers=%v", w.Header())
	}
	for _, forbidden := range []string{"email", "user_id", "order_id", "session", "token", "dsn", "password", "path"} {
		if strings.Contains(w.Body.String(), forbidden) {
			t.Fatalf("sensitive key %q present", forbidden)
		}
	}
}

func TestMetricsConcurrentReadOnly(t *testing.T) {
	var calls int
	var mu sync.Mutex
	h := newHandler(
		func(context.Context) error { return nil },
		func() postgresPoolMetrics {
			mu.Lock()
			calls++
			mu.Unlock()
			return postgresPoolMetrics{MaxConns: 4}
		},
		func() goRuntimeMetrics { return goRuntimeMetrics{Goroutines: 1} },
		func() httpMetricsSnapshot { return httpMetricsSnapshot{Routes: []httpRouteSnapshot{}} },
		time.Second,
	)
	const requests = 32
	var wg sync.WaitGroup
	wg.Add(requests)
	for range requests {
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			h.Metrics(w, httptest.NewRequest(http.MethodGet, "/metrics/runtime", nil))
			if w.Code != http.StatusOK {
				t.Errorf("status=%d", w.Code)
			}
		}()
	}
	wg.Wait()
	if calls != requests {
		t.Fatalf("pool stat calls=%d", calls)
	}
}

func TestMetricsFromPGXPoolAndGoRuntime(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://unused:unused@127.0.0.1:1/unused?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 7
	config.MinConns = 0
	config.MinIdleConns = 0
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	h := NewHandler(pool)
	w := httptest.NewRecorder()
	h.Metrics(w, httptest.NewRequest(http.MethodGet, "/metrics/runtime", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"max_conns":7`) || !strings.Contains(w.Body.String(), `"goroutines":`) || !strings.Contains(w.Body.String(), `"heap_alloc_bytes":`) || !strings.Contains(w.Body.String(), `"gc_cycles":`) {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}
