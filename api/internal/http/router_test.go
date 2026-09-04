package http

import (
	"context"
	"encoding/json"
	"errors"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
	"net/http"
	"net/http/httptest"
	"reflect"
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
		{"GET", "/auth/test", 404, ""},
		{"POST", "/auth/logout", 404, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			a := &authenticator{}
			// Toute entrée dans le middleware serait une régression pour ces routes publiques.
			validator := sessionValidatorFunc(func(context.Context, string) (sessions.Identity, error) {
				t.Fatal("validator appelé sur une route publique ou inconnue")
				return sessions.Identity{}, nil
			})
			middleware := auth.RequireAuthentication(validator, auth.CookieConfig{})
			router := NewRouter(auth.NewHandler(a, creator{t}, auth.CookieConfig{}), func(next http.Handler) http.Handler {
				protected := middleware(next)
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Fatal("middleware atteint sur une route publique ou inconnue")
					protected.ServeHTTP(w, r)
				})
			})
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

// Le middleware réel et le vrai Me passent par NewRouter. Une enveloppe de test
// compte l'entrée dans le middleware et l'accès au handler, sans les remplacer.
func TestRouterMe(t *testing.T) {
	for _, local := range []bool{false, true} {
		mode := "production"
		if local {
			mode = "local"
		}
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				name, method                                          string
				cookie                                                bool
				err                                                   error
				status, middlewareCalls, validatorCalls, handlerCalls int
			}{
				{name: "get_sans_cookie", method: "GET", status: 401, middlewareCalls: 1},
				{name: "get_invalide", method: "GET", cookie: true, err: sessions.ErrInvalidSession, status: 401, middlewareCalls: 1, validatorCalls: 1},
				{name: "get_technique", method: "GET", cookie: true, err: errors.New("PRIVATE_DETAIL"), status: 500, middlewareCalls: 1, validatorCalls: 1},
				{name: "get_valide", method: "GET", cookie: true, status: 200, middlewareCalls: 1, validatorCalls: 1, handlerCalls: 1},
				{name: "post", method: "POST", cookie: true, status: 405},
				{name: "put", method: "PUT", cookie: true, status: 405},
				{name: "delete", method: "DELETE", cookie: true, status: 405},
				{name: "head_valide", method: "HEAD", cookie: true, status: 200, middlewareCalls: 1, validatorCalls: 1, handlerCalls: 1},
				{name: "head_sans_cookie", method: "HEAD", status: 401, middlewareCalls: 1},
				{name: "head_technique", method: "HEAD", cookie: true, err: errors.New("PRIVATE_DETAIL"), status: 500, middlewareCalls: 1, validatorCalls: 1},
			} {
				t.Run(tc.name, func(t *testing.T) {
					cookieConfig := auth.CookieConfig{LocalHTTP: local}
					identity := sessions.Identity{UserID: 42, Email: "Client@example.invalid", Role: "USER", CustomerType: "INDIVIDUAL"}
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					middlewareCalls, validatorCalls, handlerCalls := 0, 0, 0
					validator := sessionValidatorFunc(func(c context.Context, token string) (sessions.Identity, error) {
						validatorCalls++
						if c != ctx || token != "test-token" {
							t.Fatal("contexte ou token incorrect")
						}
						return identity, tc.err
					})
					middleware := auth.RequireAuthentication(validator, cookieConfig)
					observedMiddleware := func(next http.Handler) http.Handler {
						protected := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							handlerCalls++
							got, ok := auth.IdentityFromContext(r.Context())
							if !ok || got != identity {
								t.Fatal("identité incorrecte avant Me")
							}
							next.ServeHTTP(w, r)
						}))
						return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							middlewareCalls++
							protected.ServeHTTP(w, r)
						})
					}
					router := NewRouter(auth.NewHandler(nil, nil, cookieConfig), observedMiddleware)
					req := httptest.NewRequest(tc.method, "/auth/me", nil).WithContext(ctx)
					if tc.cookie {
						req.AddCookie(&http.Cookie{Name: cookieConfig.Name(), Value: "test-token"})
					}
					w := httptest.NewRecorder()
					router.ServeHTTP(w, req)
					if w.Code != tc.status {
						t.Fatalf("statut obtenu %d, attendu %d", w.Code, tc.status)
					}
					if middlewareCalls != tc.middlewareCalls || validatorCalls != tc.validatorCalls || handlerCalls != tc.handlerCalls {
						t.Fatalf("appels middleware/validator/Me = %d/%d/%d, attendus %d/%d/%d", middlewareCalls, validatorCalls, handlerCalls, tc.middlewareCalls, tc.validatorCalls, tc.handlerCalls)
					}
					response := w.Result()
					defer response.Body.Close()
					if tc.status == 405 {
						if response.Header.Get("Allow") != "GET, HEAD" {
							t.Fatal("Allow incorrect")
						}
						if response.Header.Get("Content-Type") == "application/json" {
							t.Fatal("405 transformé en JSON auth")
						}
						return
					}
					if response.Header.Get("Content-Type") != "application/json" || response.Header.Get("Cache-Control") != "no-store" {
						t.Fatal("headers JSON/no-store incorrects")
					}
					if _, exists := response.Header["Set-Cookie"]; exists {
						t.Fatal("cookie inattendu")
					}
					// ResponseRecorder n'applique pas la suppression du corps HEAD effectuée
					// par un vrai serveur. Pour HEAD, seuls statut, appels et headers sont testés.
					if tc.method == "HEAD" {
						return
					}
					var got map[string]any
					if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
						t.Fatal(err)
					}
					want := map[string]any{"user": map[string]any{"id": "42", "email": identity.Email, "role": identity.Role, "customer_type": identity.CustomerType}}
					if tc.status != 200 {
						code, message := "unauthorized", "Authentification requise."
						if tc.status == 500 {
							code, message = "internal_error", "Une erreur interne est survenue."
						}
						want = map[string]any{"error": map[string]any{"code": code, "message": message}}
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatal("réponse publique incorrecte")
					}
				})
			}
		})
	}
}
