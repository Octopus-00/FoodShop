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
