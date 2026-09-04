package auth

import (
	"context"
	"errors"
	"net/http"

	"foodshop/api/internal/sessions"
)

// SessionValidator sépare HTTP du service concret et permet des tests sans SQL.
type SessionValidator interface {
	Validate(context.Context, string) (sessions.Identity, error)
}

// Une clé privée typée évite les collisions avec les clés des autres packages.
// Seule Identity est ajoutée : ni token, ni hash, ni SessionRecord.
type identityContextKey struct{}

// IdentityFromContext effectue une assertion typée ; absent ou mauvais type
// donne la valeur zéro et false. Le contexte conserve aussi délais et annulation.
func IdentityFromContext(ctx context.Context) (sessions.Identity, bool) {
	identity, ok := ctx.Value(identityContextKey{}).(sessions.Identity)
	return identity, ok
}

// RequireAuthentication enveloppe un handler sans enregistrer de route.
// Le token reste opaque : décodage et hash appartiennent au service sessions.
func RequireAuthentication(validator SessionValidator, cookieConfig CookieConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Cookie(name) choisit le premier doublon. CookiesNamed permet de refuser
			// cette ambiguïté, y compris entre plusieurs lignes de l'en-tête Cookie.
			cookies := r.CookiesNamed(cookieConfig.Name())
			// Une valeur vide ne peut désigner une session : inutile d'appeler le service.
			if len(cookies) != 1 || cookies[0].Value == "" {
				writeAuthenticationError(w, http.StatusUnauthorized)
				return
			}
			identity, err := validator.Validate(r.Context(), cookies[0].Value)
			if errors.Is(err, sessions.ErrInvalidSession) {
				writeAuthenticationError(w, http.StatusUnauthorized)
				return
			}
			if err != nil {
				writeAuthenticationError(w, http.StatusInternalServerError)
				return
			}
			// WithContext copie la requête en conservant ses autres propriétés.
			// Aucun secret supplémentaire n'est stocké dans le contexte dérivé.
			ctx := context.WithValue(r.Context(), identityContextKey{}, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// 401 regroupe toutes les invalidités normales ; 500 désigne une panne technique.
// Les causes internes restent privées. Réutiliser le helper JSON de handler.go
// conserve le contrat d'erreur sans refactoriser Login.
func writeAuthenticationError(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusUnauthorized {
		writeLoginError(w, status, "unauthorized", "Authentification requise.")
		return
	}
	writeLoginError(w, status, "internal_error", "Une erreur interne est survenue.")
}
