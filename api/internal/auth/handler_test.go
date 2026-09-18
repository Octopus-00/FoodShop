package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"foodshop/api/internal/sessions"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Ce double en fonction remplace le service : aucun serveur ni PostgreSQL requis.
type authenticatorFunc func(context.Context, string, string) (AuthenticatedUser, error)

func (f authenticatorFunc) Authenticate(ctx context.Context, email, password string) (AuthenticatedUser, error) {
	return f(ctx, email, password)
}

var _ Authenticator = (*Service)(nil)

func TestLogin(t *testing.T) {
	const secret = "  SENTINEL_PASSWORD_38E  "
	const sensitive = "SENTINEL_INTERNAL_HASH_38E"
	const email = "Client@Example.COM"
	const canonicalEmail = "client@example.com"
	encode := func(email, password string) string {
		data, err := json.Marshal(map[string]string{"email": email, "password": password})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	valid := encode(email, secret)
	// Table-driven : chaque ligne fixe entrée, erreur simulée et réponse attendue.
	for _, tc := range []struct {
		name, contentType, body string
		serviceErr              error
		status                  int
		code                    string
	}{
		{"A_S_T_U_success", "application/json", valid, nil, 200, ""},
		{"B_refused", "application/json", valid, fmt.Errorf("wrapped: %w", ErrInvalidCredentials), 401, "invalid_credentials"},
		{"C_technical", "application/json", valid, errors.New(secret + sensitive), 500, "internal_error"},
		{"D_missing_content_type", "", valid, nil, 415, "unsupported_media_type"},
		{"E_wrong_content_type", "text/plain", valid, nil, 415, "unsupported_media_type"},
		{"E_malformed_content_type", "application/json; broken", valid, nil, 415, "unsupported_media_type"},
		{"F_charset", "application/json; charset=utf-8", valid, nil, 200, ""},
		{"G_malformed", "application/json", valid[:len(valid)-1], nil, 400, "invalid_request"},
		{"H_unknown", "application/json", valid[:len(valid)-1] + `,"unknown":true}`, nil, 400, "invalid_request"},
		{"I_number", "application/json", `{"email":12,"password":"x"}`, nil, 400, "invalid_request"},
		{"I_password_object", "application/json", `{"email":"a@b.com","password":{}}`, nil, 400, "invalid_request"},
		{"I_array", "application/json", `[]`, nil, 400, "invalid_request"},
		{"I_null", "application/json", `null`, nil, 400, "invalid_request"},
		{"I_null_field", "application/json", `{"email":null,"password":"x"}`, nil, 400, "invalid_request"},
		{"J_missing_email", "application/json", `{"password":"x"}`, nil, 400, "invalid_request"},
		{"K_missing_password", "application/json", `{"email":"a@b.com"}`, nil, 400, "invalid_request"},
		{"L_empty_email", "application/json", encode("", secret), nil, 400, "invalid_request"},
		{"M_bad_email", "application/json", encode("invalid", secret), nil, 400, "invalid_request"},
		{"M_display_name", "application/json", encode("Client <a@b.com>", secret), nil, 400, "invalid_request"},
		{"T_email_spaces", "application/json", encode(" "+email+" ", secret), nil, 400, "invalid_request"},
		{"N_long_email", "application/json", encode(strings.Repeat("a", 244)+"@example.com", secret), nil, 400, "invalid_request"},
		{"O_empty_password", "application/json", encode(email, ""), nil, 400, "invalid_request"},
		{"P_long_password", "application/json", encode(email, strings.Repeat("é", 513)), nil, 400, "invalid_request"},
		{"Q_large_valid_prefix", "application/json", valid + strings.Repeat(" ", maxLoginBody), nil, 413, "payload_too_large"},
		{"Q_large_invalid", "application/json", "!" + strings.Repeat("x", maxLoginBody), nil, 413, "payload_too_large"},
		{"Q_exact_limit", "application/json", valid + strings.Repeat(" ", maxLoginBody-len(valid)), nil, 200, ""},
		{"R_second_object", "application/json", valid + `{}`, nil, 400, "invalid_request"},
		{"R_second_null", "application/json", valid + `null`, nil, 400, "invalid_request"},
		{"R_trailing_junk", "application/json", valid + `!`, nil, 400, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			fake := authenticatorFunc(func(gotCtx context.Context, gotEmail, gotPassword string) (AuthenticatedUser, error) {
				calls++
				if gotCtx != ctx || gotEmail != canonicalEmail || gotPassword != secret {
					t.Fatal("S/T: contexte, email canonique ou password incorrect")
				}
				return AuthenticatedUser{ID: 9223372036854775807, Email: canonicalEmail, FirstName: "Camille", LastName: "Martin", Role: "USER", CustomerType: "INDIVIDUAL"}, tc.serviceErr
			})
			// NewRequest construit une requête en mémoire ; NewRecorder capture la réponse.
			request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(tc.body)).WithContext(ctx)
			request.Header.Set("Content-Type", tc.contentType)
			request.ContentLength = -1 // La limite doit fonctionner sans longueur annoncée.
			recorder := httptest.NewRecorder()
			sessionCalls := 0
			creator := newSessionCreator(t, func(c context.Context, id int64) (sessions.CreatedSession, error) {
				sessionCalls++
				if calls != 1 || c != ctx || id != 9223372036854775807 {
					t.Fatal("ordre, contexte ou ID incorrect")
				}
				return sessions.CreatedSession{Token: "SESSION_SECRET", CSRFToken: "CSRF_SECRET", ExpiresAt: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}, nil
			})
			NewHandler(fake, creator, CookieConfig{}).Login(recorder, request)
			wantSessionCalls := 0
			if tc.status == 200 {
				wantSessionCalls = 1
			}
			if sessionCalls != wantSessionCalls {
				t.Fatal("session créée malgré échec préalable")
			}
			if recorder.Code != tc.status {
				t.Fatalf("statut obtenu %d, attendu %d", recorder.Code, tc.status)
			}
			if recorder.Header().Get("Content-Type") != "application/json" {
				t.Fatal("W: Content-Type incorrect")
			}
			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("X: cache autorisé")
			}
			if tc.status != 200 && recorder.Header().Get("Set-Cookie") != "" {
				t.Fatal("cookie inattendu")
			}
			expectedCalls := 0
			if tc.status == 200 || tc.status == 401 || tc.status == 500 {
				expectedCalls = 1
			}
			if calls != expectedCalls {
				t.Fatal("nombre d'appels service incorrect")
			}
			// Décoder en map vérifie aussi l'absence de champs supplémentaires et le type ID.
			var got map[string]any
			decoder := json.NewDecoder(recorder.Body)
			raw := recorder.Body.String()
			if err := decoder.Decode(&got); err != nil {
				t.Fatal("réponse JSON invalide")
			}
			var extra any
			if decoder.Decode(&extra) != io.EOF {
				t.Fatal("réponse JSON multiple")
			}
			if tc.status == 200 {
				want := map[string]any{"user": map[string]any{"id": "9223372036854775807", "email": canonicalEmail, "first_name": "Camille", "last_name": "Martin", "role": "USER", "customer_type": "INDIVIDUAL"}}
				if !reflect.DeepEqual(got, want) {
					t.Fatal("A/U/V: DTO public incorrect")
				}
			} else {
				messages := map[string]string{
					"invalid_request":        "Requête de connexion invalide.",
					"unsupported_media_type": "Content-Type application/json requis.",
					"invalid_credentials":    "Email ou mot de passe incorrect.",
					"internal_error":         "Une erreur interne est survenue.",
					"payload_too_large":      "Corps de requête trop volumineux.",
				}
				want := map[string]any{"error": map[string]any{"code": tc.code, "message": messages[tc.code]}}
				if !reflect.DeepEqual(got, want) {
					t.Fatal("réponse d'erreur incorrecte")
				}
			}
			for _, value := range []string{secret, sensitive, "PasswordHash", "password_hash", "SESSION_SECRET", "CSRF_SECRET"} {
				if strings.Contains(raw, value) {
					t.Fatal("V: donnée sensible exposée")
				}
			}
		})
	}
}

func TestLoginFieldBoundaries(t *testing.T) {
	// Vérifier que les limites sont inclusives et que password est compté en octets.
	email := strings.Repeat("a", 243) + "@example.com" // 255 caractères.
	password := strings.Repeat("é", 512)               // 1024 octets UTF-8.
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	calls := 0
	handler := NewHandler(authenticatorFunc(func(_ context.Context, e, p string) (AuthenticatedUser, error) {
		calls++
		if e != email || p != password {
			t.Fatal("valeur limite transformée")
		}
		return AuthenticatedUser{}, nil
	}), newSessionCreator(t, func(context.Context, int64) (sessions.CreatedSession, error) {
		return sessions.CreatedSession{Token: "test"}, nil
	}), CookieConfig{})
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.Login(recorder, request)
	if recorder.Code != 200 || calls != 1 {
		t.Fatal("limite inclusive refusée")
	}
}

func TestLoginSQLLikeCredentialsCannotBypassAuthentication(t *testing.T) {
	passwords := []string{`'`, `''`, `' OR 1=1 --`, `UNION SELECT`, `'; SELECT 1; --`, `é ç İ 東京 '`, "nul\x00value"}
	for _, password := range passwords {
		t.Run(fmt.Sprintf("%q", password), func(t *testing.T) {
			calls := 0
			handler := NewHandler(authenticatorFunc(func(_ context.Context, email, gotPassword string) (AuthenticatedUser, error) {
				calls++
				if email != "client@example.invalid" || gotPassword != password {
					t.Fatal("credentials transformed before authentication")
				}
				return AuthenticatedUser{}, ErrInvalidCredentials
			}), newSessionCreator(t, func(context.Context, int64) (sessions.CreatedSession, error) {
				t.Fatal("session created for rejected credentials")
				return sessions.CreatedSession{}, nil
			}), CookieConfig{})
			body, _ := json.Marshal(map[string]string{"email": "client@example.invalid", "password": password})
			request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(string(body)))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.Login(response, request)
			if response.Code != http.StatusUnauthorized || calls != 1 || !strings.Contains(response.Body.String(), `"code":"invalid_credentials"`) || strings.Contains(response.Body.String(), password) {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, calls, response.Body.String())
			}
		})
	}
}

// Ce double garde Create configurable pour Login et refuse toute révocation.
// Il satisfait le contrat composé sans ouvrir de connexion PostgreSQL.
type sessionManagerDouble struct {
	t      *testing.T
	create func(context.Context, int64) (sessions.CreatedSession, error)
}

func newSessionCreator(t *testing.T, create func(context.Context, int64) (sessions.CreatedSession, error)) sessionManagerDouble {
	return sessionManagerDouble{t: t, create: create}
}

func (d sessionManagerDouble) Create(ctx context.Context, id int64) (sessions.CreatedSession, error) {
	return d.create(ctx, id)
}

func (d sessionManagerDouble) RevokeWithCSRF(context.Context, string, string) error {
	d.t.Fatal("révocation inattendue depuis Login")
	return nil
}

// Ces affectations vérifient la compatibilité des méthodes à la compilation.
var _ SessionManager = (*sessions.Service)(nil)
var _ SessionManager = sessionManagerDouble{}

// Cette enveloppe détecte une écriture anticipée, même un WriteHeader(200)
// sans body, que la valeur initiale de NewRecorder ne permet pas de distinguer.
type writeTracker struct {
	*httptest.ResponseRecorder
	started bool
}

func (w *writeTracker) WriteHeader(code int) { w.started = true; w.ResponseRecorder.WriteHeader(code) }
func (w *writeTracker) Write(p []byte) (int, error) {
	w.started = true
	return w.ResponseRecorder.Write(p)
}

func TestLoginSessionCookie(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		fail, local, partial bool
	}{
		{"production", false, false, false}, {"session_error", true, false, false}, {"partial_error", true, false, true}, {"local_explicit", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expires := time.Date(2030, 1, 2, 8, 0, 0, 0, time.UTC)
			w := &writeTracker{ResponseRecorder: httptest.NewRecorder()}
			authCalled := false
			auth := authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
				authCalled = true
				return AuthenticatedUser{ID: 42}, nil
			})
			creator := newSessionCreator(t, func(context.Context, int64) (sessions.CreatedSession, error) {
				if !authCalled || w.started || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("écriture avant persistance")
				}
				result := sessions.CreatedSession{Token: "SESSION_SECRET", CSRFToken: "CSRF_SECRET", ExpiresAt: expires}
				if tc.fail {
					if !tc.partial {
						result = sessions.CreatedSession{}
					}
					return result, errors.New("SESSION_SECRET CSRF_SECRET")
				}
				return result, nil
			})
			request := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"email":"a@example.com","password":"secret"}`))
			request.Header.Set("Content-Type", "application/json")
			NewHandler(auth, creator, CookieConfig{LocalHTTP: tc.local}).Login(w, request)
			// Response.Cookies parse réellement Set-Cookie pour vérifier ses attributs.
			cookies := w.Result().Cookies()
			if tc.fail {
				if w.Code != 500 || len(cookies) != 0 || len(w.Header().Values("Set-Cookie")) != 0 || strings.Contains(w.Body.String(), "user") {
					t.Fatal("succès partiel après échec session")
				}
				var got loginErrorResponse
				if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Error.Code != "internal_error" || got.Error.Message != "Une erreur interne est survenue." {
					t.Fatal("erreur publique incorrecte")
				}
			} else {
				if w.Code != 200 || len(cookies) != 2 || len(w.Header().Values("Set-Cookie")) != 2 {
					t.Fatal("cookie manquant")
				}
				c := cookies[0]
				name := "__Host-foodshop_session"
				if tc.local {
					name = "foodshop_session"
				}
				if c.Name != name || c.Value != "SESSION_SECRET" || c.Path != "/" || !c.HttpOnly || c.Secure == tc.local || c.SameSite != http.SameSiteLaxMode || c.Domain != "" || !c.Expires.Equal(expires) || c.MaxAge != 0 {
					t.Fatal("attribut cookie incorrect")
				}
				csrf := cookies[1]
				csrfName := "__Host-foodshop_csrf"
				if tc.local {
					csrfName = "foodshop_csrf"
				}
				if csrf.Name != csrfName || csrf.Value != "CSRF_SECRET" || csrf.Value == c.Value ||
					csrf.Path != "/" || csrf.HttpOnly || csrf.Secure == tc.local ||
					csrf.SameSite != http.SameSiteLaxMode || csrf.Domain != "" ||
					!csrf.Expires.Equal(expires) || !csrf.Expires.Equal(c.Expires) || csrf.MaxAge != 0 {
					t.Fatal("attribut cookie CSRF incorrect")
				}
				for _, header := range w.Result().Header.Values("Set-Cookie") {
					if strings.Contains(header, "Max-Age") || strings.Contains(header, "Domain=") {
						t.Fatal("MaxAge ou Domain inattendu")
					}
				}
			}
			if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("headers incorrects")
			}
			for _, secret := range []string{"SESSION_SECRET", "CSRF_SECRET"} {
				if strings.Contains(w.Body.String(), secret) {
					t.Fatal("secret dans JSON")
				}
			}
		})
	}
}

func TestCookieConfigName(t *testing.T) {
	if (CookieConfig{}).Name() != "__Host-foodshop_session" {
		t.Fatal("nom production incorrect")
	}
	if (CookieConfig{LocalHTTP: true}).Name() != "foodshop_session" {
		t.Fatal("nom local incorrect")
	}
}

func TestCookieConfigCSRFName(t *testing.T) {
	if (CookieConfig{}).CSRFName() != "__Host-foodshop_csrf" {
		t.Fatal("nom CSRF production incorrect")
	}
	if (CookieConfig{LocalHTTP: true}).CSRFName() != "foodshop_csrf" {
		t.Fatal("nom CSRF local incorrect")
	}
}
