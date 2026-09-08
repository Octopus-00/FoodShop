package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/sessions"
)

// Le double reçoit le token opaque et remplace toute persistance réelle.
type validatorFunc func(context.Context, string) (sessions.Identity, error)

func (f validatorFunc) Validate(ctx context.Context, token string) (sessions.Identity, error) {
	return f(ctx, token)
}

var _ SessionValidator = (*sessions.Service)(nil)

func TestRequireAuthentication(t *testing.T) {
	const prod = "__Host-foodshop_session"
	const local = "foodshop_session"
	const token = " opaque_TOKEN== " // Les espaces cités et '=' doivent être transmis tels quels.
	identity := sessions.Identity{UserID: 42, Email: "test@example.invalid", Role: "USER", CustomerType: "INDIVIDUAL"}
	for _, tc := range []struct {
		name          string
		local         bool
		cookies       []string
		err           error
		status, calls int
	}{
		{name: "absent", status: 401},
		{name: "vide", cookies: []string{prod + "="}, status: 401},
		{name: "mauvais_nom_production", cookies: []string{local + "=x"}, status: 401},
		{name: "mauvais_nom_local", local: true, cookies: []string{prod + "=x"}, status: 401},
		{name: "doublons", cookies: []string{prod + "=x; " + prod + "=y"}, status: 401},
		{name: "doublons_multilignes", cookies: []string{prod + "=x", prod + "=y"}, status: 401},
		{name: "doublon_vide", cookies: []string{prod + "=; " + prod + "=x"}, status: 401},
		{name: "production", cookies: []string{prod + "=\"" + token + "\""}, status: 204, calls: 1},
		{name: "local", local: true, cookies: []string{local + "=\"" + token + "\""}, status: 204, calls: 1},
		{name: "autre_nom_ignore", cookies: []string{local + "=other; " + prod + "=\"" + token + "\""}, status: 204, calls: 1},
		{name: "invalide", cookies: []string{prod + "=\"" + token + "\""}, err: sessions.ErrInvalidSession, status: 401, calls: 1},
		{name: "invalide_encapsulee", cookies: []string{prod + "=\"" + token + "\""}, err: fmt.Errorf("PRIVATE_DETAIL: %w", sessions.ErrInvalidSession), status: 401, calls: 1},
		{name: "technique", cookies: []string{prod + "=\"" + token + "\""}, err: errors.New("PRIVATE_DETAIL"), status: 500, calls: 1},
		{name: "annulation", cookies: []string{prod + "=\"" + token + "\""}, err: context.Canceled, status: 500, calls: 1},
		{name: "delai", cookies: []string{prod + "=\"" + token + "\""}, err: context.DeadlineExceeded, status: 500, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := httptest.NewRequest("POST", "/test?q=1", strings.NewReader("body")).WithContext(ctx)
			req.Header["Cookie"] = tc.cookies
			calls, nextCalls := 0, 0
			validator := validatorFunc(func(c context.Context, value string) (sessions.Identity, error) {
				calls++
				if c != ctx || value != token {
					t.Fatal("contexte ou token modifié")
				}
				return identity, tc.err
			})
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalls++
				got, ok := IdentityFromContext(r.Context())
				if !ok || got != identity {
					t.Fatal("identité incorrecte")
				}
				if r.Method != req.Method || r.URL != req.URL || r.Body != req.Body || !reflect.DeepEqual(r.Header, req.Header) || r.Context().Done() != ctx.Done() {
					t.Fatal("requête ou annulation modifiée")
				}
				// La valeur ajoutée est exactement Identity, sans enveloppe contenant un secret.
				if reflect.TypeOf(r.Context().Value(identityContextKey{})) != reflect.TypeOf(identity) {
					t.Fatal("type context incorrect")
				}
				w.WriteHeader(204)
			})
			w := httptest.NewRecorder()
			RequireAuthentication(validator, CookieConfig{LocalHTTP: tc.local})(next).ServeHTTP(w, req)
			if w.Code != tc.status || calls != tc.calls {
				t.Fatal("statut ou appels validator incorrects")
			}
			wantNext := 0
			if tc.status == 204 {
				wantNext = 1
			}
			if nextCalls != wantNext {
				t.Fatal("next appelé après échec")
			}
			if _, ok := IdentityFromContext(req.Context()); ok {
				t.Fatal("contexte original modifié")
			}
			if tc.status != 204 {
				want := "{\"error\":{\"code\":\"unauthorized\",\"message\":\"Authentification requise.\"}}\n"
				if tc.status == 500 {
					want = "{\"error\":{\"code\":\"internal_error\",\"message\":\"Une erreur interne est survenue.\"}}\n"
				}
				if w.Body.String() != want {
					t.Fatal("erreur publique non générique")
				}
				if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("headers incorrects")
				}
			}
		})
	}
}

func TestIdentityFromContext(t *testing.T) {
	for _, ctx := range []context.Context{context.Background(), context.WithValue(context.Background(), identityContextKey{}, "wrong type")} {
		if identity, ok := IdentityFromContext(ctx); ok || identity != (sessions.Identity{}) {
			t.Fatal("identité inattendue")
		}
	}
	// Whitelist : seuls les quatre champs non secrets sont autorisés.
	typ := reflect.TypeOf(sessions.Identity{})
	names := []string{"UserID", "Email", "Role", "CustomerType"}
	if typ.NumField() != len(names) {
		t.Fatal("champ sensible potentiel")
	}
	for i, name := range names {
		if typ.Field(i).Name != name {
			t.Fatal("champ inattendu")
		}
	}
}

// Le double ne valide pas la cryptographie : les tests sessions la couvrent.
// Il vérifie le contrat HTTP et peut retourner une identité partielle avec erreur.
type csrfValidatorFunc func(context.Context, string, string) (sessions.Identity, error)

func (f csrfValidatorFunc) ValidateWithCSRF(ctx context.Context, token, csrf string) (sessions.Identity, error) {
	return f(ctx, token, csrf)
}

var _ CSRFSessionValidator = (*sessions.Service)(nil)
var _ SessionCreator = (*sessions.Service)(nil)
var _ SessionRevoker = (*sessions.Service)(nil)

func TestRequireMutationAuthentication(t *testing.T) {
	const token = "SESSION_SECRET"
	const csrf = "CSRF_SECRET"
	identity := sessions.Identity{UserID: 42, Email: "test@example.invalid", Role: "USER", CustomerType: "INDIVIDUAL"}
	for _, local := range []bool{false, true} {
		config := CookieConfig{LocalHTTP: local}
		for _, tc := range []struct {
			name       string
			headers    []string
			wantCSRF   string
			err        error
			status     int
			cookieMode string
		}{
			{name: "A_success", headers: []string{csrf}, wantCSRF: csrf, status: 204},
			{name: "B_invalid_absent", err: sessions.ErrInvalidSession, status: 401},
			{name: "C_invalid_wrong", headers: []string{"WRONG"}, wantCSRF: "WRONG", err: sessions.ErrInvalidSession, status: 401},
			{name: "invalid_duplicate", headers: []string{csrf, csrf}, err: sessions.ErrInvalidSession, status: 401},
			{name: "D_absent", err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "E_empty", headers: []string{""}, err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "F_wrong", headers: []string{"WRONG"}, wantCSRF: "WRONG", err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "G_duplicate_same", headers: []string{csrf, csrf}, err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "H_duplicate_different", headers: []string{csrf, "OTHER"}, err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "I_comma", headers: []string{csrf + ",OTHER"}, wantCSRF: csrf + ",OTHER", err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "J_technical", headers: []string{csrf}, wantCSRF: csrf, err: errors.New("PRIVATE_DETAIL"), status: 500},
			{name: "K_exact_spaces", headers: []string{" " + csrf + " "}, wantCSRF: " " + csrf + " ", err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "L_no_cookie_fallback", cookieMode: "csrf_correct", err: sessions.ErrInvalidCSRFToken, status: 403},
			{name: "M_wrong_cookie_valid_header", cookieMode: "csrf_wrong", headers: []string{csrf}, wantCSRF: csrf, status: 204},
			{name: "session_absent", cookieMode: "absent", status: 401},
			{name: "session_empty", cookieMode: "empty", status: 401},
			{name: "session_duplicates", cookieMode: "duplicate", status: 401},
			{name: "session_wrong_name", cookieMode: "wrong_name", status: 401},
		} {
			t.Run(fmt.Sprintf("%t/%s", local, tc.name), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				req := httptest.NewRequest("POST", "/test", nil).WithContext(ctx)
				req.Header["X-Csrf-Token"] = tc.headers
				switch tc.cookieMode {
				case "absent":
				case "empty":
					req.AddCookie(&http.Cookie{Name: config.Name()})
				case "wrong_name":
					req.AddCookie(&http.Cookie{Name: "wrong_session", Value: token})
				default:
					req.AddCookie(&http.Cookie{Name: config.Name(), Value: token})
				}
				if tc.cookieMode == "duplicate" {
					req.AddCookie(&http.Cookie{Name: config.Name(), Value: token})
				}
				if tc.cookieMode == "csrf_correct" {
					req.AddCookie(&http.Cookie{Name: config.CSRFName(), Value: csrf})
				}
				if tc.cookieMode == "csrf_wrong" {
					req.AddCookie(&http.Cookie{Name: config.CSRFName(), Value: "WRONG"})
				}
				calls, nextCalls := 0, 0
				validator := csrfValidatorFunc(func(c context.Context, sessionToken, csrfToken string) (sessions.Identity, error) {
					calls++
					if c != ctx || sessionToken != token || csrfToken != tc.wantCSRF {
						t.Fatal("paramètres transformés")
					}
					return identity, tc.err
				})
				next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					nextCalls++
					got, ok := IdentityFromContext(r.Context())
					if !ok || got != identity || r.Context().Done() != ctx.Done() {
						t.Fatal("identité ou contexte incorrect")
					}
					w.WriteHeader(204)
				})
				w := httptest.NewRecorder()
				RequireMutationAuthentication(validator, config)(next).ServeHTTP(w, req)
				wantCalls := 1
				if tc.cookieMode == "absent" || tc.cookieMode == "empty" || tc.cookieMode == "duplicate" || tc.cookieMode == "wrong_name" {
					wantCalls = 0
				}
				wantNext := 0
				if tc.status == 204 {
					wantNext = 1
				}
				if w.Code != tc.status || calls != wantCalls || nextCalls != wantNext {
					t.Fatal("statut ou appels incorrects")
				}
				if _, ok := IdentityFromContext(ctx); ok {
					t.Fatal("contexte original modifié")
				}
				if len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("cookie inattendu")
				}
				if tc.status != 204 {
					code, message := "unauthorized", "Authentification requise."
					if tc.status == 403 {
						code, message = "csrf_invalid", "Vérification CSRF refusée."
					}
					if tc.status == 500 {
						code, message = "internal_error", "Une erreur interne est survenue."
					}
					want := fmt.Sprintf("{\"error\":{\"code\":%q,\"message\":%q}}\n", code, message)
					if w.Body.String() != want || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json" {
						t.Fatal("erreur publique incorrecte")
					}
				}
			})
		}
	}
}

func TestRequireAdminAllowsExactAdmin(t *testing.T) {
	identity := sessions.Identity{
		UserID: 42, Email: "admin-sensitive@example.invalid",
		Role: "ADMIN", CustomerType: "INDIVIDUAL",
	}
	ctx := context.WithValue(context.Background(), identityContextKey{}, identity)
	req := httptest.NewRequest("TRACE", "/admin/test", nil).WithContext(ctx)
	nextCalls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalls++
		got, ok := IdentityFromContext(r.Context())
		if !ok || got != identity || r.Context() != ctx || r.Method != "TRACE" {
			t.Fatal("identité, contexte ou méthode modifiés")
		}
		w.Header().Set("X-Next", "preserved")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("next body"))
	})
	w := httptest.NewRecorder()
	RequireAdmin(next).ServeHTTP(w, req)
	if nextCalls != 1 || w.Code != http.StatusCreated || w.Body.String() != "next body" || w.Header().Get("X-Next") != "preserved" {
		t.Fatal("ADMIN refusé ou réponse du handler suivant modifiée")
	}
}

func TestRequireAdminRefusesNonAdminRoles(t *testing.T) {
	for _, role := range []string{"USER", "EMPLOYEE", "UNKNOWN", "", "SUPERADMIN", "admin"} {
		t.Run(role, func(t *testing.T) {
			identity := sessions.Identity{
				UserID: 9223372036854775807,
				Email:  "private-role-test@example.invalid", Role: role,
				CustomerType: "PRIVATE_CUSTOMER_TYPE",
			}
			ctx := context.WithValue(context.Background(), identityContextKey{}, identity)
			req := httptest.NewRequest(http.MethodDelete, "/admin/test", nil).WithContext(ctx)
			nextCalls := 0
			w := httptest.NewRecorder()
			RequireAdmin(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				nextCalls++
			})).ServeHTTP(w, req)

			want := "{\"error\":{\"code\":\"forbidden\",\"message\":\"Accès interdit.\"}}\n"
			if nextCalls != 0 || w.Code != http.StatusForbidden || w.Body.String() != want {
				t.Fatal("rôle non ADMIN incorrectement traité")
			}
			if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("headers forbidden incorrects")
			}
			for _, private := range []string{role, identity.Email, identity.CustomerType, fmt.Sprint(identity.UserID), "foodshop_session", "X-CSRF-Token"} {
				if private != "" && strings.Contains(w.Body.String(), private) {
					t.Fatal("donnée interne présente dans la réponse")
				}
			}
		})
	}
}

func TestRequireAdminWithoutIdentityIsInternalError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/test", nil)
	nextCalls := 0
	w := httptest.NewRecorder()
	RequireAdmin(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		nextCalls++
	})).ServeHTTP(w, req)

	want := "{\"error\":{\"code\":\"internal_error\",\"message\":\"Une erreur interne est survenue.\"}}\n"
	if nextCalls != 0 || w.Code != http.StatusInternalServerError || w.Body.String() != want {
		t.Fatal("identité absente incorrectement traitée")
	}
	if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("headers internal_error incorrects")
	}
	for _, private := range []string{"identity", "ADMIN", "role", "cookie", "session", "csrf"} {
		if strings.Contains(strings.ToLower(w.Body.String()), strings.ToLower(private)) {
			t.Fatal("détail interne présent dans la réponse")
		}
	}
}
