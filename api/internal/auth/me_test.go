package auth

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"foodshop/api/internal/sessions"
)

func TestMe(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int64
		want string
	}{
		{name: "identite_presente", id: 42, want: "42"},
		{name: "int64_maximal", id: math.MaxInt64, want: "9223372036854775807"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			identity := sessions.Identity{
				UserID: tc.id, Email: "Client@example.invalid", Role: "USER", CustomerType: "INDIVIDUAL",
			}
			// On reproduit uniquement le contexte transmis par le middleware, sans
			// valider de session ni démarrer un serveur ou une connexion PostgreSQL.
			ctx := context.WithValue(context.Background(), identityContextKey{}, identity)
			req := httptest.NewRequest(http.MethodGet, "/auth/me", nil).WithContext(ctx)
			w := httptest.NewRecorder()
			// Les dépendances nil prouvent que Me fonctionne sans Authenticate/Create.
			NewHandler(nil, nil, CookieConfig{}).Me(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("statut obtenu %d, attendu 200", w.Code)
			}
			got := decodeMeResponse(t, w)
			user, ok := got["user"].(map[string]any)
			if !ok || len(got) != 1 {
				t.Fatal("racine JSON attendue : uniquement l'objet user")
			}
			id, ok := user["id"].(string)
			if !ok || id != tc.want {
				t.Fatal("id doit être une chaîne décimale exacte, sans perte")
			}
			want := map[string]any{
				"id": tc.want, "email": identity.Email, "role": identity.Role, "customer_type": identity.CustomerType,
			}
			if !reflect.DeepEqual(user, want) {
				t.Fatal("les quatre champs publics doivent correspondre exactement à l'identité")
			}
			// La liste explicite documente les exclusions ; la comparaison exacte
			// ci-dessus refuse également tout autre champ ajouté par inadvertance.
			for _, field := range []string{
				"first_name", "last_name", "active", "password_hash", "token", "token_hash",
				"csrf", "csrf_token", "csrf_token_hash", "session", "sessions", "SessionRecord",
				"timestamps", "created_at", "last_seen_at", "expires_at", "revoked_at",
			} {
				if _, exists := user[field]; exists {
					t.Errorf("champ interdit dans user : %s", field)
				}
				if _, exists := got[field]; exists {
					t.Errorf("champ interdit à la racine : %s", field)
				}
			}
		})
	}
}

func TestMeMissingIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{name: "absente", ctx: context.Background()},
		{name: "mauvais_type", ctx: context.WithValue(context.Background(), identityContextKey{}, "wrong type")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/auth/me", nil).WithContext(tc.ctx)
			w := httptest.NewRecorder()
			NewHandler(nil, nil, CookieConfig{}).Me(w, req)
			if w.Code != http.StatusInternalServerError {
				t.Fatalf("statut obtenu %d, attendu 500", w.Code)
			}
			got := decodeMeResponse(t, w)
			want := map[string]any{"error": map[string]any{
				"code": "internal_error", "message": "Une erreur interne est survenue.",
			}}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("erreur publique générique incorrecte")
			}
		})
	}
}

// Ce helper vérifie les headers réellement envoyés et décode un unique objet
// JSON. Les assertions portent sur la structure, pas sur l'ordre des clés.
func decodeMeResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	response := w.Result()
	defer response.Body.Close()
	if response.Header.Get("Content-Type") != "application/json" {
		t.Error("Content-Type incorrect")
	}
	if response.Header.Get("Cache-Control") != "no-store" {
		t.Error("Cache-Control incorrect")
	}
	if _, exists := response.Header["Set-Cookie"]; exists {
		t.Error("aucun Set-Cookie ne doit être défini")
	}
	decoder := json.NewDecoder(response.Body)
	var got map[string]any
	if err := decoder.Decode(&got); err != nil {
		t.Fatalf("réponse JSON invalide : %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatal("un unique objet JSON est attendu")
	}
	return got
}
