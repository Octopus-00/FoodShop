package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/observability"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/subcategories"
	"github.com/jackc/pgx/v5/pgxpool"
)

type unavailableObservabilityPool struct{}

func (unavailableObservabilityPool) Ping(context.Context) error {
	return errors.New("PRIVATE_DATABASE_DETAIL")
}

func (unavailableObservabilityPool) Stat() *pgxpool.Stat { return nil }

func TestHealthRemainsLiveWhenReadinessFails(t *testing.T) {
	infrastructure := observability.NewHandler(unavailableObservabilityPool{})
	router := observabilityRouter(infrastructure)
	for _, tc := range []struct {
		path       string
		wantStatus int
		wantBody   string
	}{
		{path: "/health", wantStatus: http.StatusOK, wantBody: `{"status":"ok"}`},
		{path: "/ready", wantStatus: http.StatusServiceUnavailable, wantBody: `{"status":"not_ready"}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.wantStatus || !strings.Contains(w.Body.String(), tc.wantBody) {
				t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "PRIVATE_DATABASE_DETAIL") {
				t.Fatal("database detail exposed")
			}
		})
	}
}

func TestInfrastructureRoutesMethods(t *testing.T) {
	router := observabilityRouter(&infrastructureHandlerDouble{})
	for _, tc := range []struct {
		method, path string
		status       int
		allow        string
	}{
		{http.MethodGet, "/ready", http.StatusNoContent, ""},
		{http.MethodHead, "/ready", http.StatusNoContent, ""},
		{http.MethodPost, "/ready", http.StatusMethodNotAllowed, "GET, HEAD"},
		{http.MethodGet, "/metrics/runtime", http.StatusNoContent, ""},
		{http.MethodHead, "/metrics/runtime", http.StatusNoContent, ""},
		{http.MethodPost, "/metrics/runtime", http.StatusMethodNotAllowed, "GET, HEAD"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("status=%d allow=%q", w.Code, w.Header().Get("Allow"))
			}
		})
	}
}

func TestPrivateProfilingRoutesAreAvailableOnFoodShopMux(t *testing.T) {
	infrastructure := observability.NewHandler(unavailableObservabilityPool{})
	router := observabilityRouter(infrastructure)
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/goroutine?debug=1"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusOK || w.Body.Len() == 0 {
				t.Fatalf("status=%d bytes=%d", w.Code, w.Body.Len())
			}
		})
	}
}

func observabilityRouter(infrastructure InfrastructureHandler) *http.ServeMux {
	return NewRouter(
		auth.NewHandler(nil, nil, auth.CookieConfig{}),
		catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
		func(next http.Handler) http.Handler { return next },
		func(next http.Handler) http.Handler { return next },
		ApplicationHandlers{Infrastructure: infrastructure},
	)
}

type infrastructureHandlerDouble struct{}

func (*infrastructureHandlerDouble) Ready(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (*infrastructureHandlerDouble) Metrics(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (*infrastructureHandlerDouble) RegisterPProf(*http.ServeMux) {}
