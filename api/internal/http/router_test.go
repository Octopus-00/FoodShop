package http

import (
	"context"
	"encoding/json"
	"errors"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Les doubles vérifient le routage sans connexion PostgreSQL.
type authenticator struct{ calls int }

func (a *authenticator) Authenticate(context.Context, string, string) (auth.AuthenticatedUser, error) {
	a.calls++
	return auth.AuthenticatedUser{}, auth.ErrInvalidCredentials
}

type creator struct{ t *testing.T }

func (c creator) RevokeWithCSRF(context.Context, string, string) error {
	c.t.Fatal("révocation inattendue")
	return nil
}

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
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			a := &authenticator{}
			// Toute entrée dans le middleware serait une régression pour ces routes publiques.
			validator := sessionValidatorFunc(func(context.Context, string) (sessions.Identity, error) {
				t.Fatal("validator appelé sur une route publique ou inconnue")
				return sessions.Identity{}, nil
			})
			middleware := auth.RequireAuthentication(validator, auth.CookieConfig{})
			router := NewRouter(auth.NewHandler(a, creator{t}, auth.CookieConfig{}), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), func(next http.Handler) http.Handler {
				protected := middleware(next)
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Fatal("middleware atteint sur une route publique ou inconnue")
					protected.ServeHTTP(w, r)
				})
			}, func(http.Handler) http.Handler {
				return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("middleware mutation inattendu") })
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
				csrf                                                  string
				err                                                   error
				status, middlewareCalls, validatorCalls, handlerCalls int
			}{
				{name: "get_sans_cookie", method: "GET", status: 401, middlewareCalls: 1},
				{name: "get_invalide", method: "GET", cookie: true, err: sessions.ErrInvalidSession, status: 401, middlewareCalls: 1, validatorCalls: 1},
				{name: "get_technique", method: "GET", cookie: true, err: errors.New("PRIVATE_DETAIL"), status: 500, middlewareCalls: 1, validatorCalls: 1},
				{name: "get_csrf_faux", method: "GET", cookie: true, csrf: "WRONG", status: 200, middlewareCalls: 1, validatorCalls: 1, handlerCalls: 1},
				{name: "head_csrf_faux", method: "HEAD", cookie: true, csrf: "WRONG", status: 200, middlewareCalls: 1, validatorCalls: 1, handlerCalls: 1},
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
					router := NewRouter(auth.NewHandler(nil, nil, cookieConfig), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), observedMiddleware, func(http.Handler) http.Handler {
						return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("middleware mutation inattendu") })
					})
					req := httptest.NewRequest(tc.method, "/auth/me", nil).WithContext(ctx)
					if tc.csrf != "" {
						req.Header.Set("X-CSRF-Token", tc.csrf)
					}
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

// Le double dédié à Logout conserve le double strict de Login inchangé.
type logoutManager struct {
	t     *testing.T
	calls int
	token string
	csrf  string
	ctx   context.Context
	err   error
}

func (d *logoutManager) Create(context.Context, int64) (sessions.CreatedSession, error) {
	d.t.Fatal("Create inattendu depuis Logout")
	return sessions.CreatedSession{}, nil
}
func (d *logoutManager) RevokeWithCSRF(ctx context.Context, token string, csrf string) error {
	d.calls++
	d.ctx, d.token, d.csrf = ctx, token, csrf
	return d.err
}

func TestRouterLogout(t *testing.T) {
	const token = "test-logout-token"
	for _, tc := range []struct {
		name, method  string
		cookies       []string
		err           error
		status, calls int
	}{
		{name: "succes", method: "POST", cookies: []string{"foodshop_session=" + token}, status: 204, calls: 1},
		{name: "csrf_refuse", method: "POST", cookies: []string{"foodshop_session=" + token}, err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1},
		{name: "inconnue", method: "POST", cookies: []string{"foodshop_session=" + token}, err: sessions.ErrSessionNotFound, status: 204, calls: 1},
		{name: "sans_cookie", method: "POST", status: 204},
		{name: "malforme", method: "POST", cookies: []string{"foodshop_session=" + token}, err: sessions.ErrInvalidSessionToken, status: 204, calls: 1},
		{name: "technique", method: "POST", cookies: []string{"foodshop_session=" + token}, err: errors.New("PRIVATE_LOGOUT_DETAIL"), status: 500, calls: 1},
		{name: "doublons", method: "POST", cookies: []string{"foodshop_session=a; foodshop_session=b"}, status: 400},
		{name: "doublons_identiques", method: "POST", cookies: []string{"foodshop_session=a; foodshop_session=a"}, status: 400},
		{name: "get", method: "GET", cookies: []string{"foodshop_session=" + token}, status: 405},
		{name: "head", method: "HEAD", cookies: []string{"foodshop_session=" + token}, status: 405},
		{name: "put", method: "PUT", cookies: []string{"foodshop_session=" + token}, status: 405},
		{name: "delete", method: "DELETE", cookies: []string{"foodshop_session=" + token}, status: 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			manager := &logoutManager{t: t, err: tc.err}
			middlewareCalls := 0
			// Ce middleware refuserait chaque requête : Logout doit le contourner.
			blocked := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					middlewareCalls++
					w.WriteHeader(http.StatusUnauthorized)
				})
			}
			router := NewRouter(auth.NewHandler(nil, manager, auth.CookieConfig{LocalHTTP: true}), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), blocked, func(http.Handler) http.Handler {
				return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("middleware mutation inattendu") })
			})
			req := httptest.NewRequest(tc.method, "/auth/logout", nil).WithContext(ctx)
			req.Header["Cookie"] = tc.cookies
			req.Header.Set("X-CSRF-Token", "CSRF_SECRET")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.status || manager.calls != tc.calls || middlewareCalls != 0 {
				t.Fatalf("status=%d Revoke=%d middleware=%d", w.Code, manager.calls, middlewareCalls)
			}
			if tc.calls == 1 && (manager.ctx != ctx || manager.token != token || manager.csrf != "CSRF_SECRET") {
				t.Fatal("token ou contexte incorrect")
			}
			res := w.Result()
			defer res.Body.Close()
			if tc.status == 405 {
				// Avec un cookie non vide, Logout appellerait Revoke et définirait no-store.
				// Leur absence, le statut et Allow prouvent le refus préalable de ServeMux.
				if res.Header.Get("Allow") != "POST" || res.Header.Get("Cache-Control") != "" {
					t.Fatal("405 incorrect ou handler atteint")
				}
				if _, ok := res.Header["Set-Cookie"]; ok {
					t.Fatal("suppression sur mauvaise méthode")
				}
				return
			}
			if res.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("cache autorisé")
			}
			if tc.status == 204 {
				if w.Body.Len() != 0 || res.Header.Get("Content-Type") != "" {
					t.Fatal("204 avec body ou Content-Type")
				}
				cookies := res.Cookies()
				if len(cookies) != 2 || len(res.Header.Values("Set-Cookie")) != 2 {
					t.Fatal("cookie manquant")
				}
				c := cookies[0]
				if c.Name != "foodshop_session" || c.Value != "" || c.Path != "/" || !c.HttpOnly || c.Secure || c.SameSite != http.SameSiteLaxMode || c.Domain != "" || c.MaxAge >= 0 || c.Expires.IsZero() {
					t.Fatal("cookie de suppression incorrect")
				}
			} else {
				if _, ok := res.Header["Set-Cookie"]; ok {
					t.Fatal("cookie supprimé après erreur")
				}
				if res.Header.Get("Content-Type") != "application/json" {
					t.Fatal("erreur non JSON")
				}
				var got map[string]any
				if json.Unmarshal(w.Body.Bytes(), &got) != nil {
					t.Fatal("JSON invalide")
				}
				code, message := "internal_error", "Une erreur interne est survenue."
				if tc.status == 403 {
					code, message = "csrf_invalid", "Vérification CSRF refusée."
				}
				if tc.status == 400 {
					code, message = "invalid_request", "Requête de déconnexion invalide."
				}
				if !reflect.DeepEqual(got, map[string]any{"error": map[string]any{"code": code, "message": message}}) {
					t.Fatal("erreur publique incorrecte")
				}
			}
		})
	}
}

type categoryServiceDouble struct {
	listCalls, createCalls, updateCalls, deleteCalls, reorderCalls int
	lastID                                                         int64
}

func (s *categoryServiceDouble) Reorder(_ context.Context, _ catalogaudience.Audience, ids []int64) ([]categories.Category, error) {
	s.reorderCalls++
	return []categories.Category{{ID: ids[0], Name: "Boissons", Active: true}}, nil
}

func (s *categoryServiceDouble) List(context.Context, catalogaudience.Audience) ([]categories.Category, error) {
	s.listCalls++
	return []categories.Category{{ID: 12, Name: "Boissons", Active: true}}, nil
}
func (s *categoryServiceDouble) Create(context.Context, catalogaudience.Audience, string, bool) (categories.Category, error) {
	s.createCalls++
	return categories.Category{ID: 12, Name: "Boissons", Active: true}, nil
}
func (s *categoryServiceDouble) Update(_ context.Context, _ catalogaudience.Audience, id int64, _ string, active bool, _ time.Time) (categories.Category, error) {
	s.updateCalls++
	s.lastID = id
	return categories.Category{ID: id, Name: "Boissons", Active: active}, nil
}
func (s *categoryServiceDouble) Delete(_ context.Context, _ catalogaudience.Audience, id int64, _ time.Time) error {
	s.deleteCalls++
	s.lastID = id
	return nil
}

type categorySessionDouble struct {
	identity                 sessions.Identity
	sessionErr, csrfErr      error
	validateCalls, csrfCalls int
}

func (v *categorySessionDouble) Validate(context.Context, string) (sessions.Identity, error) {
	v.validateCalls++
	return v.identity, v.sessionErr
}
func (v *categorySessionDouble) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	v.csrfCalls++
	if v.sessionErr != nil {
		return sessions.Identity{}, v.sessionErr
	}
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return v.identity, v.csrfErr
}

func newCategoryRouter(service *categoryServiceDouble, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(
		auth.NewHandler(nil, nil, config),
		catalog.NewHandler(nil, nil),
		categories.NewHandler(service),
		subcategories.NewHandler(nil),
		products.NewHandler(nil),
		promotions.NewHandler(nil),
		orders.NewHandler(nil),
		auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config),
	)
}

func categoryRequest(method, path, csrf string) *http.Request {
	var body *strings.Reader
	switch method {
	case http.MethodPost:
		body = strings.NewReader(`{"name":"Boissons","active":true}`)
	case http.MethodPut:
		body = strings.NewReader(`{"name":"Boissons","active":false,"expected_updated_at":"2026-09-10T12:00:00Z"}`)
	case http.MethodDelete:
		body = strings.NewReader(`{"expected_updated_at":"2026-09-10T12:00:00Z"}`)
	default:
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func TestRouterCategoriesGetAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, method, role string
		sessionErr         error
		status, calls      int
	}{
		{"admin", "GET", "ADMIN", nil, 200, 1},
		{"admin_without_csrf", "GET", "ADMIN", nil, 200, 1},
		{"head_admin", "HEAD", "ADMIN", nil, 200, 1},
		{"user", "GET", "USER", nil, 403, 0},
		{"employee", "GET", "EMPLOYEE", nil, 403, 0},
		{"invalid_session", "GET", "", sessions.ErrInvalidSession, 401, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &categoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newCategoryRouter(service, validator).ServeHTTP(w, categoryRequest(tc.method, "/admin/categories", ""))
			if w.Code != tc.status || service.listCalls != tc.calls || validator.validateCalls != 1 || validator.csrfCalls != 0 {
				t.Fatal("chaîne GET/HEAD categories incorrecte")
			}
			if tc.status == 403 && !strings.Contains(w.Body.String(), `"code":"forbidden"`) {
				t.Fatal("refus de rôle incorrect")
			}
			if tc.status == 401 && !strings.Contains(w.Body.String(), `"code":"unauthorized"`) {
				t.Fatal("session invalide incorrecte")
			}
		})
	}
}

func TestRouterCategoriesMutationPriority(t *testing.T) {
	for _, tc := range []struct {
		name, role, csrf string
		sessionErr       error
		status, calls    int
		code             string
	}{
		{"session_before_csrf", "", "", sessions.ErrInvalidSession, 401, 0, "unauthorized"},
		{"csrf_before_user", "USER", "WRONG", nil, 403, 0, "csrf_invalid"},
		{"csrf_absent_admin", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"user_after_valid_csrf", "USER", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"employee_after_valid_csrf", "EMPLOYEE", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"admin", "ADMIN", "VALID_CSRF", nil, 201, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &categoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newCategoryRouter(service, validator).ServeHTTP(w, categoryRequest("POST", "/admin/categories", tc.csrf))
			if w.Code != tc.status || service.createCalls != tc.calls || validator.validateCalls != 0 || validator.csrfCalls != 1 {
				t.Fatal("priorité mutation categories incorrecte")
			}
			if tc.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatal("code public incorrect")
			}
		})
	}
}

func TestRouterCategoriesPutDelete(t *testing.T) {
	for _, tc := range []struct {
		method string
		csrf   string
		status int
		calls  int
	}{
		{"PUT", "VALID_CSRF", 200, 1},
		{"DELETE", "VALID_CSRF", 204, 1},
		{"PUT", "", 403, 0},
		{"DELETE", "", 403, 0},
	} {
		t.Run(tc.method+tc.csrf, func(t *testing.T) {
			service := &categoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: "ADMIN"}}
			w := httptest.NewRecorder()
			newCategoryRouter(service, validator).ServeHTTP(w, categoryRequest(tc.method, "/admin/categories/12", tc.csrf))
			calls := service.updateCalls
			if tc.method == "DELETE" {
				calls = service.deleteCalls
			}
			if w.Code != tc.status || calls != tc.calls || (tc.calls == 1 && service.lastID != 12) {
				t.Fatal("route, CSRF ou PathValue PUT/DELETE incorrect")
			}
		})
	}
}

func TestRouterCategoriesReorderAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role, csrf string
		sessionErr       error
		status, calls    int
	}{{"admin", "ADMIN", "VALID_CSRF", nil, 200, 1}, {"missing csrf", "ADMIN", "", nil, 403, 0}, {"user", "USER", "VALID_CSRF", nil, 403, 0}, {"employee", "EMPLOYEE", "VALID_CSRF", nil, 403, 0}, {"invalid session", "", "VALID_CSRF", sessions.ErrInvalidSession, 401, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			service := &categoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}, sessionErr: tc.sessionErr}
			r := httptest.NewRequest(http.MethodPut, "/admin/categories/order?customer_type=INDIVIDUAL", strings.NewReader(`{"ids":["12"]}`))
			r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-CSRF-Token", tc.csrf)
			w := httptest.NewRecorder()
			newCategoryRouter(service, validator).ServeHTTP(w, r)
			if w.Code != tc.status || service.reorderCalls != tc.calls || validator.csrfCalls != 1 {
				t.Fatalf("status=%d calls=%d csrf=%d body=%s", w.Code, service.reorderCalls, validator.csrfCalls, w.Body.String())
			}
		})
	}
}

func TestRouterCategoriesMethodSelection(t *testing.T) {
	for _, tc := range []struct {
		method, path, allow string
		status              int
	}{
		{"PUT", "/admin/categories", "GET, HEAD, POST", 405},
		{"DELETE", "/admin/categories", "GET, HEAD, POST", 405},
		{"GET", "/admin/categories/12", "DELETE, PUT", 405},
		{"POST", "/admin/categories/12", "DELETE, PUT", 405},
		{"GET", "/admin/unknown", "", 404},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			service := &categoryServiceDouble{}
			validator := &categorySessionDouble{}
			w := httptest.NewRecorder()
			newCategoryRouter(service, validator).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("status=%d allow=%q", w.Code, w.Header().Get("Allow"))
			}
			if validator.validateCalls != 0 || validator.csrfCalls != 0 || service.listCalls+service.createCalls+service.updateCalls+service.deleteCalls != 0 {
				t.Fatal("middleware ou handler atteint avant 405/404")
			}
		})
	}
}

type subcategoryServiceDouble struct {
	listCalls, createCalls, updateCalls, deleteCalls, reorderCalls int
	lastID                                                         int64
}

func (s *subcategoryServiceDouble) Reorder(_ context.Context, _ catalogaudience.Audience, categoryID int64, ids []int64) ([]subcategories.Subcategory, error) {
	s.reorderCalls++
	return []subcategories.Subcategory{{ID: ids[0], CategoryID: categoryID, Name: "Sodas", Active: true}}, nil
}

func (s *subcategoryServiceDouble) List(context.Context, catalogaudience.Audience) ([]subcategories.Subcategory, error) {
	s.listCalls++
	return []subcategories.Subcategory{{ID: 12, CategoryID: 4, Name: "Sodas", Active: true}}, nil
}
func (s *subcategoryServiceDouble) Create(context.Context, catalogaudience.Audience, int64, string, bool) (subcategories.Subcategory, error) {
	s.createCalls++
	return subcategories.Subcategory{ID: 12, CategoryID: 4, Name: "Sodas", Active: true}, nil
}
func (s *subcategoryServiceDouble) Update(_ context.Context, _ catalogaudience.Audience, id, _ int64, _ string, active bool, _ time.Time) (subcategories.Subcategory, error) {
	s.updateCalls++
	s.lastID = id
	return subcategories.Subcategory{ID: id, CategoryID: 4, Name: "Sodas", Active: active}, nil
}
func (s *subcategoryServiceDouble) Delete(_ context.Context, _ catalogaudience.Audience, id int64, _ time.Time) error {
	s.deleteCalls++
	s.lastID = id
	return nil
}

func newSubcategoryRouter(service *subcategoryServiceDouble, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(
		auth.NewHandler(nil, nil, config),
		catalog.NewHandler(nil, nil),
		categories.NewHandler(nil),
		subcategories.NewHandler(service),
		products.NewHandler(nil),
		promotions.NewHandler(nil),
		orders.NewHandler(nil),
		auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config),
	)
}

func subcategoryRequest(method, path, csrf string) *http.Request {
	body := strings.NewReader("")
	switch method {
	case http.MethodPost:
		body = strings.NewReader(`{"category_id":"4","name":"Sodas","active":true}`)
	case http.MethodPut:
		body = strings.NewReader(`{"category_id":"4","name":"Sodas","active":false,"expected_updated_at":"2026-09-10T12:00:00Z"}`)
	case http.MethodDelete:
		body = strings.NewReader(`{"expected_updated_at":"2026-09-10T12:00:00Z"}`)
	}
	req := httptest.NewRequest(method, path, body)
	req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func TestRouterSubcategoriesGetAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, method, role string
		sessionErr         error
		status, calls      int
	}{
		{"admin", "GET", "ADMIN", nil, 200, 1},
		{"head_admin", "HEAD", "ADMIN", nil, 200, 1},
		{"user", "GET", "USER", nil, 403, 0},
		{"employee", "GET", "EMPLOYEE", nil, 403, 0},
		{"invalid_session", "GET", "", sessions.ErrInvalidSession, 401, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &subcategoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newSubcategoryRouter(service, validator).ServeHTTP(w, subcategoryRequest(tc.method, "/admin/subcategories", ""))
			if w.Code != tc.status || service.listCalls != tc.calls || validator.validateCalls != 1 || validator.csrfCalls != 0 {
				t.Fatal("chaîne GET/HEAD subcategories incorrecte")
			}
			if tc.status == 403 && !strings.Contains(w.Body.String(), `"code":"forbidden"`) {
				t.Fatal("refus de rôle incorrect")
			}
			if tc.status == 401 && !strings.Contains(w.Body.String(), `"code":"unauthorized"`) {
				t.Fatal("session invalide incorrecte")
			}
		})
	}
}

func TestRouterSubcategoriesPostPriority(t *testing.T) {
	for _, tc := range []struct {
		name, role, csrf string
		sessionErr       error
		status, calls    int
		code             string
	}{
		{"session_before_csrf", "", "", sessions.ErrInvalidSession, 401, 0, "unauthorized"},
		{"csrf_absent", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"csrf_incorrect", "ADMIN", "WRONG", nil, 403, 0, "csrf_invalid"},
		{"user_after_valid_csrf", "USER", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"admin", "ADMIN", "VALID_CSRF", nil, 201, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &subcategoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newSubcategoryRouter(service, validator).ServeHTTP(w, subcategoryRequest("POST", "/admin/subcategories", tc.csrf))
			if w.Code != tc.status || service.createCalls != tc.calls || validator.validateCalls != 0 || validator.csrfCalls != 1 {
				t.Fatal("priorité POST subcategories incorrecte")
			}
			if tc.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatal("code public incorrect")
			}
		})
	}
}

func TestRouterSubcategoriesPutDelete(t *testing.T) {
	for _, tc := range []struct {
		name, method, role, csrf string
		status, calls            int
	}{
		{"put_admin", "PUT", "ADMIN", "VALID_CSRF", 200, 1},
		{"put_csrf", "PUT", "ADMIN", "WRONG", 403, 0},
		{"put_user", "PUT", "USER", "VALID_CSRF", 403, 0},
		{"delete_admin", "DELETE", "ADMIN", "VALID_CSRF", 204, 1},
		{"delete_csrf", "DELETE", "ADMIN", "WRONG", 403, 0},
		{"delete_user", "DELETE", "USER", "VALID_CSRF", 403, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &subcategoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}}
			w := httptest.NewRecorder()
			newSubcategoryRouter(service, validator).ServeHTTP(w, subcategoryRequest(tc.method, "/admin/subcategories/12", tc.csrf))
			calls := service.updateCalls
			if tc.method == "DELETE" {
				calls = service.deleteCalls
			}
			if w.Code != tc.status || calls != tc.calls || validator.csrfCalls != 1 || (tc.calls == 1 && service.lastID != 12) {
				t.Fatal("route, priorité ou PathValue PUT/DELETE subcategories incorrect")
			}
		})
	}
}

func TestRouterSubcategoriesReorderAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role, csrf string
		status, calls    int
	}{{"admin", "ADMIN", "VALID_CSRF", 200, 1}, {"missing csrf", "ADMIN", "", 403, 0}, {"user", "USER", "VALID_CSRF", 403, 0}, {"employee", "EMPLOYEE", "VALID_CSRF", 403, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			service := &subcategoryServiceDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: tc.role}}
			r := httptest.NewRequest(http.MethodPut, "/admin/subcategories/order?customer_type=INDIVIDUAL", strings.NewReader(`{"category_id":"4","ids":["12"]}`))
			r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-CSRF-Token", tc.csrf)
			w := httptest.NewRecorder()
			newSubcategoryRouter(service, validator).ServeHTTP(w, r)
			if w.Code != tc.status || service.reorderCalls != tc.calls || validator.csrfCalls != 1 {
				t.Fatalf("status=%d calls=%d csrf=%d body=%s", w.Code, service.reorderCalls, validator.csrfCalls, w.Body.String())
			}
		})
	}
}

func TestRouterSubcategoriesMethodSelection(t *testing.T) {
	for _, tc := range []struct {
		method, path, allow string
		status              int
	}{
		{"PATCH", "/admin/subcategories/1", "DELETE, PUT", 405},
		// Les patterns PUT/DELETE reconnaissent ce chemin : net/http répond donc 405 à GET.
		{"GET", "/admin/subcategories/1", "DELETE, PUT", 405},
		{"GET", "/admin/subcategories/1/unknown", "", 404},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			service := &subcategoryServiceDouble{}
			validator := &categorySessionDouble{}
			w := httptest.NewRecorder()
			newSubcategoryRouter(service, validator).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("status=%d allow=%q", w.Code, w.Header().Get("Allow"))
			}
			if validator.validateCalls != 0 || validator.csrfCalls != 0 || service.listCalls+service.createCalls+service.updateCalls+service.deleteCalls != 0 {
				t.Fatal("middleware ou handler atteint avant 405/404")
			}
		})
	}
}
