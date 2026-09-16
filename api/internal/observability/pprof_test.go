package observability

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPProfHandlersAreRegisteredOnExplicitMux(t *testing.T) {
	mux := http.NewServeMux()
	new(Handler).RegisterPProf(mux)

	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{path: "/debug/pprof/", contentType: "text/html", contains: "Types of profiles available"},
		{path: "/debug/pprof/heap", contentType: "application/octet-stream"},
		{path: "/debug/pprof/allocs", contentType: "application/octet-stream"},
		{path: "/debug/pprof/threadcreate", contentType: "application/octet-stream"},
		{path: "/debug/pprof/block", contentType: "application/octet-stream"},
		{path: "/debug/pprof/mutex", contentType: "application/octet-stream"},
		{path: "/debug/pprof/goroutine?debug=1", contentType: "text/plain", contains: "goroutine profile"},
		{path: "/debug/pprof/cmdline", contentType: "text/plain"},
		{path: "/debug/pprof/symbol", contentType: "text/plain"},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
			}
			if !strings.HasPrefix(response.Header().Get("Content-Type"), tc.contentType) {
				t.Fatalf("Content-Type=%q", response.Header().Get("Content-Type"))
			}
			if tc.contains != "" && !strings.Contains(response.Body.String(), tc.contains) {
				t.Fatalf("body does not contain %q", tc.contains)
			}
		})
	}
}

func TestPProfCPUProfileShort(t *testing.T) {
	mux := http.NewServeMux()
	new(Handler).RegisterPProf(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/pprof/profile?seconds=1", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
	}
	reader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatalf("CPU profile is not gzip data: %v", err)
	}
	decompressed, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read CPU profile: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if len(decompressed) == 0 {
		t.Fatal("CPU profile is empty")
	}
}

func TestPProfTraceEndpointIsWiredWithoutLongCapture(t *testing.T) {
	mux := http.NewServeMux()
	new(Handler).RegisterPProf(mux)
	_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/debug/pprof/trace", nil))
	if pattern != "GET /debug/pprof/trace" {
		t.Fatalf("pattern=%q", pattern)
	}
}
