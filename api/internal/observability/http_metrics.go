package observability

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	unmatchedMethod  = "UNMATCHED"
	unmatchedPattern = "UNMATCHED"
	methodNotAllowed = "METHOD_NOT_ALLOWED"
)

var (
	durationUpperBounds = [...]time.Duration{
		5 * time.Millisecond,
		10 * time.Millisecond,
		25 * time.Millisecond,
		50 * time.Millisecond,
		100 * time.Millisecond,
		250 * time.Millisecond,
		500 * time.Millisecond,
		time.Second,
		2 * time.Second,
		5 * time.Second,
	}
	knownMethods = [...]string{
		http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodOptions,
	}
)

// HTTPMetrics aggregates bounded, low-cardinality traffic observations. Route
// entries can only come from ServeMux patterns or the two fixed fallback
// categories, regardless of URL IDs or query strings.
type HTTPMetrics struct {
	inFlight           atomic.Int64
	requestsTotal      atomic.Uint64
	responseBytesTotal atomic.Uint64
	routes             sync.Map // map[string]*httpRouteMetrics
	now                func() time.Time
}

type httpRouteMetrics struct {
	method        string
	pattern       string
	inFlight      atomic.Int64
	requests      atomic.Uint64
	responseBytes atomic.Uint64
	statuses      [600]atomic.Uint64
	durations     [len(durationUpperBounds) + 1]atomic.Uint64
}

type httpMetricsSnapshot struct {
	InFlight           int64               `json:"in_flight"`
	RequestsTotal      uint64              `json:"requests_total"`
	ResponseBytesTotal uint64              `json:"response_bytes_total"`
	Routes             []httpRouteSnapshot `json:"routes"`
}

type httpRouteSnapshot struct {
	Method          string                   `json:"method"`
	Pattern         string                   `json:"pattern"`
	Requests        uint64                   `json:"requests"`
	InFlight        int64                    `json:"in_flight"`
	ResponseBytes   uint64                   `json:"response_bytes"`
	Statuses        []httpStatusSnapshot     `json:"statuses"`
	DurationBuckets []durationBucketSnapshot `json:"duration_buckets"`
}

type httpStatusSnapshot struct {
	Code     int    `json:"code"`
	Requests uint64 `json:"requests"`
}

type durationBucketSnapshot struct {
	UpperBoundNanoseconds *int64 `json:"upper_bound_nanoseconds"`
	// Requests is cumulative through the upper bound. A nil upper bound is
	// the +Inf bucket and therefore equals the route's completed request count.
	Requests uint64 `json:"requests"`
}

func NewHTTPMetrics() *HTTPMetrics {
	return &HTTPMetrics{now: time.Now}
}

// Middleware observes the complete ServeMux execution, including auth and
// CSRF middleware. Infrastructure probes are excluded so monitoring traffic
// does not alter the application traffic snapshot.
func (metrics *HTTPMetrics) Middleware(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, pattern := matchedRoute(mux, r)
		if isInfrastructurePattern(pattern) {
			mux.ServeHTTP(w, r)
			return
		}

		route := metrics.route(method, pattern)
		metrics.inFlight.Add(1)
		route.inFlight.Add(1)
		started := metrics.now()
		writer := &metricsResponseWriter{ResponseWriter: w}
		completed := false
		defer func() {
			status := writer.status
			if status == 0 {
				status = http.StatusOK
				if !completed {
					status = http.StatusInternalServerError
				}
			}
			metrics.observe(route, status, writer.bytes, metrics.now().Sub(started))
		}()

		mux.ServeHTTP(writer, r)
		completed = true
	})
}

func (metrics *HTTPMetrics) observe(route *httpRouteMetrics, status int, responseBytes uint64, duration time.Duration) {
	metrics.inFlight.Add(-1)
	route.inFlight.Add(-1)
	metrics.requestsTotal.Add(1)
	route.requests.Add(1)
	metrics.responseBytesTotal.Add(responseBytes)
	route.responseBytes.Add(responseBytes)
	if status >= 100 && status < len(route.statuses) {
		route.statuses[status].Add(1)
	}
	route.durations[durationBucket(duration)].Add(1)
}

func (metrics *HTTPMetrics) route(method, pattern string) *httpRouteMetrics {
	key := method + "\x00" + pattern
	if existing, ok := metrics.routes.Load(key); ok {
		return existing.(*httpRouteMetrics)
	}
	created := &httpRouteMetrics{method: method, pattern: pattern}
	actual, _ := metrics.routes.LoadOrStore(key, created)
	return actual.(*httpRouteMetrics)
}

func (metrics *HTTPMetrics) snapshot() httpMetricsSnapshot {
	// Each field is race-safe and each route is internally bounded. Independent
	// atomic loads can differ by an in-flight completion, which is acceptable for
	// an operational snapshot and avoids a global request-path lock.
	snapshot := httpMetricsSnapshot{
		InFlight:           metrics.inFlight.Load(),
		RequestsTotal:      metrics.requestsTotal.Load(),
		ResponseBytesTotal: metrics.responseBytesTotal.Load(),
		Routes:             []httpRouteSnapshot{},
	}
	metrics.routes.Range(func(_, value any) bool {
		route := value.(*httpRouteMetrics)
		statuses := make([]httpStatusSnapshot, 0)
		for code := 100; code < len(route.statuses); code++ {
			if requests := route.statuses[code].Load(); requests != 0 {
				statuses = append(statuses, httpStatusSnapshot{Code: code, Requests: requests})
			}
		}
		buckets := make([]durationBucketSnapshot, 0, len(route.durations))
		var cumulative uint64
		for index := range route.durations {
			cumulative += route.durations[index].Load()
			var upperBound *int64
			if index < len(durationUpperBounds) {
				value := durationUpperBounds[index].Nanoseconds()
				upperBound = &value
			}
			buckets = append(buckets, durationBucketSnapshot{
				UpperBoundNanoseconds: upperBound,
				Requests:              cumulative,
			})
		}
		snapshot.Routes = append(snapshot.Routes, httpRouteSnapshot{
			Method:          route.method,
			Pattern:         route.pattern,
			Requests:        route.requests.Load(),
			InFlight:        route.inFlight.Load(),
			ResponseBytes:   route.responseBytes.Load(),
			Statuses:        statuses,
			DurationBuckets: buckets,
		})
		return true
	})
	sort.Slice(snapshot.Routes, func(i, j int) bool {
		if snapshot.Routes[i].Method == snapshot.Routes[j].Method {
			return snapshot.Routes[i].Pattern < snapshot.Routes[j].Pattern
		}
		return snapshot.Routes[i].Method < snapshot.Routes[j].Method
	})
	return snapshot
}

func matchedRoute(mux *http.ServeMux, r *http.Request) (string, string) {
	_, registered := mux.Handler(r)
	if registered != "" {
		return splitPattern(registered)
	}
	for _, method := range knownMethods {
		if method == r.Method {
			continue
		}
		probe := r.Clone(r.Context())
		probe.Method = method
		if _, pattern := mux.Handler(probe); pattern != "" {
			return methodNotAllowed, methodNotAllowed
		}
	}
	return unmatchedMethod, unmatchedPattern
}

func splitPattern(registered string) (string, string) {
	method, pattern, found := strings.Cut(registered, " ")
	if !found {
		return "ANY", registered
	}
	return method, pattern
}

func isInfrastructurePattern(pattern string) bool {
	if strings.HasPrefix(pattern, "/debug/") {
		return true
	}
	switch pattern {
	case "/health", "/ready", "/metrics/runtime":
		return true
	default:
		return false
	}
}

func durationBucket(duration time.Duration) int {
	for index, upperBound := range durationUpperBounds {
		if duration <= upperBound {
			return index
		}
	}
	return len(durationUpperBounds)
}

type metricsResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  uint64
}

func (writer *metricsResponseWriter) WriteHeader(status int) {
	// net/http permits informational 1xx responses before the single final
	// status. Only that final status belongs in the request metrics.
	if status >= 200 && writer.status == 0 {
		writer.status = status
	}
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *metricsResponseWriter) Write(body []byte) (int, error) {
	if writer.status == 0 {
		writer.status = http.StatusOK
	}
	written, err := writer.ResponseWriter.Write(body)
	writer.bytes += uint64(written)
	return written, err
}

// Unwrap lets http.ResponseController retain access to optional capabilities
// such as flushing or hijacking without falsely advertising unsupported ones.
func (writer *metricsResponseWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}
