package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Les handlers concurrents et les ResponseController vérifient que l'instrumentation capture le
// premier statut tout en gardant des labels bornés aux motifs ServeMux.
func TestMetricsResponseWriter(t *testing.T) {
	tests := []struct {
		name       string
		write      func(http.ResponseWriter)
		wantStatus int
		wantBytes  uint64
	}{
		{name: "implicit 200", write: func(w http.ResponseWriter) { _, _ = w.Write([]byte("food")) }, wantStatus: 200, wantBytes: 4},
		{name: "explicit status", write: func(w http.ResponseWriter) { w.WriteHeader(202) }, wantStatus: 202},
		{name: "informational then final", write: func(w http.ResponseWriter) { w.WriteHeader(103); w.WriteHeader(200) }, wantStatus: 200},
		{name: "first status wins", write: func(w http.ResponseWriter) { w.WriteHeader(401); w.WriteHeader(503) }, wantStatus: 401},
		{name: "multiple writes", write: func(w http.ResponseWriter) { _, _ = w.Write([]byte("food")); _, _ = w.Write([]byte("shop")) }, wantStatus: 200, wantBytes: 8},
		{name: "304 without body", write: func(w http.ResponseWriter) { w.WriteHeader(304) }, wantStatus: 304},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writer := &metricsResponseWriter{ResponseWriter: recorder}
			tc.write(writer)
			if writer.status != tc.wantStatus || writer.bytes != tc.wantBytes {
				t.Fatalf("status=%d bytes=%d", writer.status, writer.bytes)
			}
		})
	}
}

func TestMetricsResponseWriterSupportsResponseControllerAndServeContent(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := &metricsResponseWriter{ResponseWriter: recorder}
	if err := http.NewResponseController(writer).Flush(); err != nil {
		t.Fatalf("flush through Unwrap: %v", err)
	}
	if !recorder.Flushed {
		t.Fatal("underlying flusher was not reached")
	}

	for _, tc := range []struct {
		name        string
		ifNoneMatch string
		wantStatus  int
		wantBytes   uint64
	}{
		{name: "content", wantStatus: 200, wantBytes: 5},
		{name: "not modified", ifNoneMatch: `"catalog-v1"`, wantStatus: 304, wantBytes: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writer := &metricsResponseWriter{ResponseWriter: recorder}
			request := httptest.NewRequest(http.MethodGet, "/image", nil)
			if tc.ifNoneMatch != "" {
				request.Header.Set("If-None-Match", tc.ifNoneMatch)
			}
			writer.Header().Set("Etag", `"catalog-v1"`)
			http.ServeContent(writer, request, "", time.Time{}, strings.NewReader("image"))
			if writer.status != tc.wantStatus || writer.bytes != tc.wantBytes {
				t.Fatalf("status=%d bytes=%d body=%q", writer.status, writer.bytes, recorder.Body.String())
			}
		})
	}
}

func TestHTTPMetricsUsesBoundedRoutePatterns(t *testing.T) {
	metrics := NewHTTPMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog/products", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("[]")) })
	mux.HandleFunc("GET /catalog/products/{id}/image", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("image")) })
	handler := metrics.Middleware(mux)

	for index := 0; index < 100; index++ {
		id := "98765432101234" + strconv.Itoa(index)
		request := httptest.NewRequest(http.MethodGet, "/catalog/products/"+id+"/image?token=private-"+id, nil)
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}
	for _, query := range []string{"?page=1", "?page=2&email=private@example.test"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/catalog/products"+query, nil))
	}
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/catalog/products/1/image", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/unknown/123456789", nil))

	snapshot := metrics.snapshot()
	if snapshot.RequestsTotal != 104 || len(snapshot.Routes) != 4 {
		t.Fatalf("requests=%d routes=%d: %#v", snapshot.RequestsTotal, len(snapshot.Routes), snapshot.Routes)
	}
	want := []struct {
		method, pattern string
		requests        uint64
	}{
		{"GET", "/catalog/products", 2},
		{"GET", "/catalog/products/{id}/image", 100},
		{methodNotAllowed, methodNotAllowed, 1},
		{unmatchedMethod, unmatchedPattern, 1},
	}
	for index, expected := range want {
		actual := snapshot.Routes[index]
		if actual.Method != expected.method || actual.Pattern != expected.pattern || actual.Requests != expected.requests {
			t.Fatalf("route %d = %#v", index, actual)
		}
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"98765432101234", "123456789", "private@example.test", "token=", "page="} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("private or high-cardinality value %q exposed in %s", forbidden, encoded)
		}
	}
}

func TestHTTPMetricsExactStatusesAndDurationBuckets(t *testing.T) {
	metrics := NewHTTPMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status/{code}", func(w http.ResponseWriter, r *http.Request) {
		status, err := strconv.Atoi(r.PathValue("code"))
		if err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(status)
	})
	handler := metrics.Middleware(mux)
	statuses := []int{200, 202, 304, 400, 401, 404, 405, 409, 429, 500, 503}
	for _, status := range statuses {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/status/"+strconv.Itoa(status), nil))
	}
	snapshot := metrics.snapshot().Routes[0]
	if len(snapshot.Statuses) != len(statuses) {
		t.Fatalf("statuses=%#v", snapshot.Statuses)
	}
	for index, status := range statuses {
		if snapshot.Statuses[index] != (httpStatusSnapshot{Code: status, Requests: 1}) {
			t.Fatalf("status %d = %#v", index, snapshot.Statuses[index])
		}
	}
	for index, upperBound := range durationUpperBounds {
		if durationBucket(upperBound) != index {
			t.Fatalf("bucket(%s)=%d", upperBound, durationBucket(upperBound))
		}
		if index > 0 && durationBucket(durationUpperBounds[index-1]+time.Nanosecond) != index {
			t.Fatalf("bucket just above %s", durationUpperBounds[index-1])
		}
	}
	if durationBucket(5*time.Second+time.Nanosecond) != len(durationUpperBounds) {
		t.Fatal("duration above 5 seconds not assigned to overflow bucket")
	}
	bucketMetrics := NewHTTPMetrics()
	bucketRoute := bucketMetrics.route("GET", "/buckets")
	bucketRoute.durations[durationBucket(5*time.Millisecond)].Add(1)
	bucketRoute.durations[durationBucket(6*time.Millisecond)].Add(1)
	bucketRoute.durations[durationBucket(6*time.Second)].Add(1)
	buckets := bucketMetrics.snapshot().Routes[0].DurationBuckets
	if buckets[0].Requests != 1 || buckets[1].Requests != 2 || buckets[len(buckets)-1].Requests != 3 || buckets[len(buckets)-1].UpperBoundNanoseconds != nil {
		t.Fatalf("buckets are not cumulative through +Inf: %#v", buckets)
	}
}

func TestHTTPMetricsConcurrency(t *testing.T) {
	metrics := NewHTTPMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /payload/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("abc"))
		_, _ = w.Write([]byte("de"))
	})
	handler := metrics.Middleware(mux)

	const requests = 1000
	var wait sync.WaitGroup
	wait.Add(requests)
	for index := 0; index < requests; index++ {
		go func(id int) {
			defer wait.Done()
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, fmt.Sprintf("/payload/%d", id), nil))
		}(index)
	}
	wait.Wait()

	snapshot := metrics.snapshot()
	if snapshot.RequestsTotal != requests || snapshot.InFlight != 0 || snapshot.ResponseBytesTotal != requests*5 || len(snapshot.Routes) != 1 {
		t.Fatalf("snapshot=%#v", snapshot)
	}
	route := snapshot.Routes[0]
	if route.Requests != requests || route.InFlight != 0 || route.ResponseBytes != requests*5 {
		t.Fatalf("route=%#v", route)
	}
}

func TestHTTPMetricsTracksInFlightDuringRequests(t *testing.T) {
	metrics := NewHTTPMetrics()
	started := make(chan struct{}, 24)
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /slow/{id}", func(w http.ResponseWriter, _ *http.Request) {
		started <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	})
	handler := metrics.Middleware(mux)

	const requests = 24
	var wait sync.WaitGroup
	wait.Add(requests)
	for index := 0; index < requests; index++ {
		go func(id int) {
			defer wait.Done()
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, fmt.Sprintf("/slow/%d", id), nil))
		}(index)
	}
	for range requests {
		<-started
	}
	during := metrics.snapshot()
	if during.InFlight != requests || len(during.Routes) != 1 || during.Routes[0].InFlight != requests || during.RequestsTotal != 0 {
		t.Fatalf("during=%#v", during)
	}
	close(release)
	wait.Wait()
	after := metrics.snapshot()
	if after.InFlight != 0 || after.Routes[0].InFlight != 0 || after.RequestsTotal != requests {
		t.Fatalf("after=%#v", after)
	}
}

func TestHTTPMetricsExcludesInfrastructureEndpoints(t *testing.T) {
	metrics := NewHTTPMetrics()
	mux := http.NewServeMux()
	for _, pattern := range []string{"GET /health", "GET /ready", "GET /metrics/runtime"} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	}
	new(Handler).RegisterPProf(mux)
	handler := metrics.Middleware(mux)
	for _, path := range []string{"/health", "/ready", "/metrics/runtime", "/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/goroutine?debug=1"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	snapshot := metrics.snapshot()
	if snapshot.RequestsTotal != 0 || snapshot.InFlight != 0 || len(snapshot.Routes) != 0 {
		t.Fatalf("infrastructure traffic recorded: %#v", snapshot)
	}
}

func TestHTTPMetricsNoWriteDefaultsTo200AndPanicIsCounted(t *testing.T) {
	metrics := NewHTTPMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /empty", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	handler := metrics.Middleware(mux)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/empty", nil))
	func() {
		defer func() { _ = recover() }()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/panic", nil))
	}()
	snapshot := metrics.snapshot()
	if snapshot.InFlight != 0 || snapshot.RequestsTotal != 2 {
		t.Fatalf("snapshot=%#v", snapshot)
	}
	if snapshot.Routes[0].Statuses[0].Code != 200 || snapshot.Routes[1].Statuses[0].Code != 500 {
		t.Fatalf("routes=%#v", snapshot.Routes)
	}
}

func TestMetricsEndpointIncludesHTTPWithoutCountingInfrastructureTraffic(t *testing.T) {
	metrics := NewHTTPMetrics()
	h := newHandler(
		func(context.Context) error { return nil },
		func() postgresPoolMetrics { return postgresPoolMetrics{} },
		func() goRuntimeMetrics { return goRuntimeMetrics{} },
		metrics.snapshot,
		time.Second,
	)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog/products", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("[]")) })
	mux.HandleFunc("GET /metrics/runtime", h.Metrics)
	new(Handler).RegisterPProf(mux)
	handler := metrics.Middleware(mux)
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/catalog/products?page=1", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/debug/pprof/heap", nil))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics/runtime", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d", response.Code)
	}
	var decoded runtimeMetricsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.HTTP.RequestsTotal != 1 || decoded.HTTP.ResponseBytesTotal != 2 || len(decoded.HTTP.Routes) != 1 {
		t.Fatalf("http=%#v", decoded.HTTP)
	}
	if decoded.HTTP.Routes[0].Pattern != "/catalog/products" {
		t.Fatalf("route=%#v", decoded.HTTP.Routes[0])
	}
}

func BenchmarkHTTPMetricsMiddleware(b *testing.B) {
	metrics := NewHTTPMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog/products/{id}/image", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("image")) })
	handler := metrics.Middleware(mux)
	b.ReportAllocs()
	for index := 0; index < b.N; index++ {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/catalog/products/42/image", nil))
	}
}
