package http

import (
	"context"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
	"net/http/httptest"
	"strings"
	"testing"
)

// Les doubles vérifient le routage sans connexion PostgreSQL.
type authenticator struct{ calls int }

func (a *authenticator) Authenticate(context.Context, string, string) (auth.AuthenticatedUser, error) {
	a.calls++
	return auth.AuthenticatedUser{}, auth.ErrInvalidCredentials
}

type creator struct{ t *testing.T }

func (c creator) Create(context.Context, int64) (sessions.CreatedSession, error) {
	c.t.Fatal("session inattendue")
	return sessions.CreatedSession{}, nil
}
func TestRouter(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
		allow        string
	}{
		{"GET", "/health", 200, ""}, {"HEAD", "/health", 200, ""},
		{"POST", "/health", 405, "GET, HEAD"}, {"POST", "/auth/login", 401, ""},
		{"GET", "/auth/login", 405, "POST"}, {"GET", "/unknown", 404, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			a := &authenticator{}
			router := NewRouter(auth.NewHandler(a, creator{t}, auth.CookieConfig{}))
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"email":"nobody@example.com","password":"test"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.status || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("status=%d allow=%q", w.Code, w.Header().Get("Allow"))
			}
			if tc.status == 401 {
				if a.calls != 1 || w.Header().Get("Content-Type") != "application/json" || !strings.Contains(w.Body.String(), "invalid_credentials") {
					t.Fatal("handler non atteint")
				}
			} else if a.calls != 0 {
				t.Fatal("auth appelée sur mauvaise route")
			}
			if tc.method == "GET" && tc.path == "/health" && !strings.Contains(w.Body.String(), "ok") {
				t.Fatal("health incorrect")
			}
		})
	}
}
