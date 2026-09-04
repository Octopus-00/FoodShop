package http

import (
	"context"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
	"net/http"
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
		// Aucune route artificielle ou future ne doit apparaître dans le routeur réel.
		{"GET", "/private", 404, ""}, {"GET", "/protected", 404, ""},
		{"GET", "/auth/test", 404, ""}, {"GET", "/auth/me", 404, ""},
		{"POST", "/auth/logout", 404, ""},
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

// Ce double satisfait le contrat public du middleware sans accès PostgreSQL.
type sessionValidatorFunc func(context.Context, string) (sessions.Identity, error)

func (f sessionValidatorFunc) Validate(ctx context.Context, token string) (sessions.Identity, error) {
	return f(ctx, token)
}

func TestAuthenticationWiring(t *testing.T) {
	// Option 2 : l'assemblage protégé existe uniquement dans ce test, sans route.
	// main branchera la même instance sessions.Service et le même CookieConfig
	// que Login lorsque la première vraie route protégée sera définie.
	for _, local := range []bool{false, true} {
		for _, invalid := range []bool{false, true} {
			name := "production"
			if local {
				name = "local"
			}
			if invalid {
				name += "_invalide"
			}
			t.Run(name, func(t *testing.T) {
				cookieConfig := auth.CookieConfig{LocalHTTP: local}
				identity := sessions.Identity{UserID: 42, Email: "test@example.invalid", Role: "USER", CustomerType: "INDIVIDUAL"}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				calls, nextCalls := 0, 0
				validator := sessionValidatorFunc(func(c context.Context, token string) (sessions.Identity, error) {
					calls++
					if c != ctx || token != "test-token" {
						t.Fatal("contexte ou token incorrect")
					}
					if invalid {
						return sessions.Identity{}, sessions.ErrInvalidSession
					}
					return identity, nil
				})
				requireAuthentication := auth.RequireAuthentication(validator, cookieConfig)
				protectedHandler := requireAuthentication(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					nextCalls++
					got, ok := auth.IdentityFromContext(r.Context())
					if !ok || got != identity {
						t.Fatal("identité absente du handler")
					}
					w.WriteHeader(http.StatusNoContent)
				}))
				req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
				req.AddCookie(&http.Cookie{Name: cookieConfig.Name(), Value: "test-token"})
				w := httptest.NewRecorder()
				protectedHandler.ServeHTTP(w, req)
				wantStatus, wantNext := http.StatusNoContent, 1
				if invalid {
					wantStatus, wantNext = http.StatusUnauthorized, 0
				}
				if w.Code != wantStatus || calls != 1 || nextCalls != wantNext {
					t.Fatal("assemblage middleware/handler incorrect")
				}
			})
		}
	}
}
