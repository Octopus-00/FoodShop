package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/sessions"
)

// Double dédié : capture la révocation sans persistance et interdit Create.
type logoutSessionDouble struct {
	t            *testing.T
	calls        int
	ctx          context.Context
	token        string
	csrf         string
	err          error
	beforeReturn func()
}

func (d *logoutSessionDouble) Create(context.Context, int64) (sessions.CreatedSession, error) {
	d.t.Fatal("Create appelé depuis Logout")
	return sessions.CreatedSession{}, nil
}
func (d *logoutSessionDouble) RevokeWithCSRF(ctx context.Context, token string, csrf string) error {
	d.calls++
	d.ctx, d.token, d.csrf = ctx, token, csrf
	d.beforeReturn()
	return d.err
}

var _ SessionManager = (*logoutSessionDouble)(nil)

func TestLogout(t *testing.T) {
	const token = "SENTINEL_LOGOUT_TOKEN"
	const detail = "SENTINEL_TECHNICAL_DETAIL"
	for _, local := range []bool{false, true} {
		mode, name, other := "production", "__Host-foodshop_session", "foodshop_session"
		if local {
			mode, name, other = "local", other, name
		}
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				name          string
				cookies       []string
				err           error
				status, calls int
				wantToken     string
				headers       []string
				wantCSRF      string
			}{
				{name: "expiree", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET"}, wantCSRF: "CSRF_SECRET", status: 204, calls: 1, wantToken: token},
				{name: "inactive", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET"}, wantCSRF: "CSRF_SECRET", status: 204, calls: 1, wantToken: token},
				{name: "user_desactive", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET"}, wantCSRF: "CSRF_SECRET", status: 204, calls: 1, wantToken: token},
				{name: "deja_revoquee", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET"}, wantCSRF: "CSRF_SECRET", status: 204, calls: 1, wantToken: token},
				{name: "csrf_correct", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET"}, wantCSRF: "CSRF_SECRET", status: 204, calls: 1, wantToken: token},
				{name: "csrf_absent", cookies: []string{name + "=" + token}, headers: nil, wantCSRF: "", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_vide", cookies: []string{name + "=" + token}, headers: []string{""}, wantCSRF: "", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_malforme", cookies: []string{name + "=" + token}, headers: []string{"!"}, wantCSRF: "!", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_noncanonique", cookies: []string{name + "=" + token}, headers: []string{"NONCANONICAL"}, wantCSRF: "NONCANONICAL", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_incorrect", cookies: []string{name + "=" + token}, headers: []string{"WRONG"}, wantCSRF: "WRONG", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_autre_session", cookies: []string{name + "=" + token}, headers: []string{"OTHER_SESSION"}, wantCSRF: "OTHER_SESSION", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_doublon_identique", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET", "CSRF_SECRET"}, wantCSRF: "", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "csrf_doublon_different", cookies: []string{name + "=" + token}, headers: []string{"CSRF_SECRET", "OTHER"}, wantCSRF: "", err: sessions.ErrInvalidCSRFToken, status: 403, calls: 1, wantToken: token},
				{name: "inconnue_csrf_absent", cookies: []string{name + "=" + token}, headers: nil, wantCSRF: "", err: fmt.Errorf("wrapped: %w", sessions.ErrSessionNotFound), status: 204, calls: 1, wantToken: token},
				{name: "inconnue_csrf_vide", cookies: []string{name + "=" + token}, headers: []string{""}, wantCSRF: "", err: fmt.Errorf("wrapped: %w", sessions.ErrSessionNotFound), status: 204, calls: 1, wantToken: token},
				{name: "inconnue_csrf_incorrect", cookies: []string{name + "=" + token}, headers: []string{"WRONG"}, wantCSRF: "WRONG", err: fmt.Errorf("wrapped: %w", sessions.ErrSessionNotFound), status: 204, calls: 1, wantToken: token},
				{name: "inconnue_csrf_doublon", cookies: []string{name + "=" + token}, headers: []string{"A", "B"}, wantCSRF: "", err: fmt.Errorf("wrapped: %w", sessions.ErrSessionNotFound), status: 204, calls: 1, wantToken: token},
				{name: "absent", status: 204},
				{name: "vide", cookies: []string{name + "="}, status: 204},
				{name: "valide", cookies: []string{name + "=" + token}, status: 204, calls: 1, wantToken: token},
				{name: "inexistante_ou_revoquee", cookies: []string{name + "=" + token}, status: 204, calls: 1, wantToken: token},
				{name: "malforme", cookies: []string{name + "=!"}, err: sessions.ErrInvalidSessionToken, status: 204, calls: 1, wantToken: "!"},
				{name: "malforme_encapsule", cookies: []string{name + "=!"}, err: fmt.Errorf("wrapped: %w", sessions.ErrInvalidSessionToken), status: 204, calls: 1, wantToken: "!"},
				{name: "token_exact", cookies: []string{name + "=\"  " + token + "==  \""}, status: 204, calls: 1, wantToken: "  " + token + "==  "},
				{name: "technique", cookies: []string{name + "=" + token}, err: errors.New(detail), status: 500, calls: 1, wantToken: token},
				{name: "technique_encapsulee", cookies: []string{name + "=" + token}, err: fmt.Errorf("wrapped: %w", errors.New(detail)), status: 500, calls: 1, wantToken: token},
				{name: "doublons_differents", cookies: []string{name + "=" + token + "; " + name + "=other"}, status: 400},
				{name: "doublons_identiques", cookies: []string{name + "=" + token + "; " + name + "=" + token}, status: 400},
				{name: "doublons_multilignes", cookies: []string{name + "=" + token, name + "=" + token}, status: 400},
				{name: "doublons_vides", cookies: []string{name + "=; " + name + "="}, status: 400},
				{name: "autre_nom", cookies: []string{other + "=" + token}, status: 204},
			} {
				t.Run(tc.name, func(t *testing.T) {
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil).WithContext(ctx)
					req.Header["Cookie"] = tc.cookies
					req.Header["X-Csrf-Token"] = tc.headers
					w := &writeTracker{ResponseRecorder: httptest.NewRecorder()}
					d := &logoutSessionDouble{t: t, err: tc.err, beforeReturn: func() {
						// Le tracker détecte aussi un WriteHeader anticipé sans body.
						if w.started || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
							t.Fatal("réponse écrite avant retour de Revoke")
						}
						if w.Header().Get("Cache-Control") != "no-store" {
							t.Fatal("no-store doit être défini dès le début")
						}
					}}
					NewHandler(nil, d, CookieConfig{LocalHTTP: local}).Logout(w, req)
					if d.calls != tc.calls {
						t.Fatalf("Revoke appelé %d fois, attendu %d", d.calls, tc.calls)
					}
					if tc.calls == 1 && (d.ctx != ctx || d.token != tc.wantToken || d.csrf != tc.wantCSRF) {
						t.Fatal("contexte ou token transformé")
					}
					res := w.Result()
					defer res.Body.Close()
					if res.StatusCode != tc.status {
						t.Fatalf("statut obtenu %d attendu %d", res.StatusCode, tc.status)
					}
					if res.Header.Get("Cache-Control") != "no-store" {
						t.Fatal("cache autorisé")
					}
					if strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), detail) || strings.Contains(w.Body.String(), "CSRF_SECRET") || strings.Contains(res.Header.Get("Set-Cookie"), token) {
						t.Fatal("donnée sensible exposée")
					}
					if tc.status == 204 {
						if w.Body.Len() != 0 {
							t.Fatal("204 avec body")
						}
						if _, ok := res.Header["Content-Type"]; ok {
							t.Fatal("Content-Type sur 204")
						}
						cookies := res.Cookies()
						if len(cookies) != 2 || len(res.Header.Values("Set-Cookie")) != 2 {
							t.Fatal("deux cookies de suppression attendus")
						}
						c := cookies[0]
						if c.Name != name || c.Value != "" || c.Path != "/" || !c.HttpOnly || c.Secure == local || c.SameSite != http.SameSiteLaxMode || c.Domain != "" || c.MaxAge >= 0 || !c.Expires.Equal(time.Unix(1, 0).UTC()) {
							t.Fatal("cookie de suppression incorrect")
						}
						csrf := cookies[1]
						if csrf.Name != (CookieConfig{LocalHTTP: local}).CSRFName() || csrf.Value != "" || csrf.Path != "/" || csrf.HttpOnly || csrf.Secure == local || csrf.SameSite != http.SameSiteLaxMode || csrf.Domain != "" || csrf.MaxAge != -1 || !csrf.Expires.Equal(time.Unix(1, 0).UTC()) {
							t.Fatal("suppression CSRF incorrecte")
						}
						for _, header := range res.Header.Values("Set-Cookie") {
							if !strings.Contains(header, "Max-Age=0") || strings.Contains(header, "Domain=") {
								t.Fatal("attributs réseau incorrects")
							}
						}
					} else {
						if _, ok := res.Header["Set-Cookie"]; ok {
							t.Fatal("cookie supprimé après erreur")
						}
						if res.Header.Get("Content-Type") != "application/json" {
							t.Fatal("erreur non JSON")
						}
						var got map[string]any
						if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
							t.Fatal("JSON invalide")
						}
						code, message := "internal_error", "Une erreur interne est survenue."
						if tc.status == 403 {
							code, message = "csrf_invalid", "Vérification CSRF refusée."
						}
						if tc.status == 400 {
							code, message = "invalid_request", "Requête de déconnexion invalide."
						}
						want := map[string]any{"error": map[string]any{"code": code, "message": message}}
						if !reflect.DeepEqual(got, want) {
							t.Fatal("contrat erreur incorrect")
						}
					}
				})
			}
		})
	}
}
