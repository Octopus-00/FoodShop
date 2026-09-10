package auth

import (
	"context"
	"errors"
	"net/http"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/sessions"
)

// SessionValidator sépare HTTP du service concret et permet des tests sans SQL.
type SessionValidator interface {
	Validate(context.Context, string) (sessions.Identity, error)
}

// CSRFSessionValidator exprime le besoin des opérations mutantes uniquement.
type CSRFSessionValidator interface {
	ValidateWithCSRF(context.Context, string, string) (sessions.Identity, error)
}

// csrfHeaderToken exige une seule valeur, même si les doublons sont identiques.
// Aucun TrimSpace ni fallback vers le cookie CSRF : la preuve vient du header.
// "" laisse le service vérifier la session avant de décider entre 401 et 403.
func csrfHeaderToken(r *http.Request) string {
	values := r.Header.Values("X-CSRF-Token")
	if len(values) != 1 {
		return ""
	}
	return values[0]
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
			token, ok := authenticationToken(r, cookieConfig)
			if !ok {
				writeAuthenticationError(w, http.StatusUnauthorized)
				return
			}
			identity, err := validator.Validate(r.Context(), token)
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

// authenticationToken partage la politique existante : un seul cookie non vide.
// CookiesNamed refuse les doublons, y compris entre plusieurs lignes Cookie.
func authenticationToken(r *http.Request, config CookieConfig) (string, bool) {
	cookies := r.CookiesNamed(config.Name())
	if len(cookies) != 1 || cookies[0].Value == "" {
		return "", false
	}
	return cookies[0].Value, true
}

// RequireMutationAuthentication laisse ValidateWithCSRF contrôler la session
// avant CSRF, puis actualiser l'activité seulement après succès. Aucune route
// n'est enregistrée ici ; Logout utilise son contrat de révocation distinct.
func RequireMutationAuthentication(validator CSRFSessionValidator, cookieConfig CookieConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := authenticationToken(r, cookieConfig)
			if !ok {
				writeAuthenticationError(w, http.StatusUnauthorized)
				return
			}
			identity, err := validator.ValidateWithCSRF(r.Context(), token, csrfHeaderToken(r))
			if errors.Is(err, sessions.ErrInvalidSession) {
				writeAuthenticationError(w, http.StatusUnauthorized)
				return
			}
			if errors.Is(err, sessions.ErrInvalidCSRFToken) {
				writeAuthenticationError(w, http.StatusForbidden)
				return
			}
			if err != nil {
				writeAuthenticationError(w, http.StatusInternalServerError)
				return
			}
			ctx := context.WithValue(r.Context(), identityContextKey{}, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAdmin réalise l'autorisation après l'authentification : il suppose que
// RequireAuthentication ou RequireMutationAuthentication a déjà placé Identity
// dans le contexte. Il ne relit ni session, ni cookie, ni preuve CSRF.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := IdentityFromContext(r.Context())
		if !ok {
			// Une identité absente signale un mauvais assemblage interne des
			// middlewares, et non une nouvelle occasion de répondre 401.
			writeAuthorizationError(w, http.StatusInternalServerError)
			return
		}
		// Seule la valeur exacte de l'enum PostgreSQL est autorisée. USER,
		// EMPLOYEE et toute valeur inconnue reçoivent le même refus public.
		if identity.Role != "ADMIN" {
			writeAuthorizationError(w, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireShopCustomer autorise uniquement les deux profils clients servis par
// le Catalogue V1. L'authentification doit avoir placé Identity dans le contexte.
func RequireShopCustomer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := IdentityFromContext(r.Context())
		if !ok {
			writeAuthorizationError(w, http.StatusInternalServerError)
			return
		}
		if identity.Role != "USER" || (identity.CustomerType != "INDIVIDUAL" && identity.CustomerType != "COMPANY") {
			writeAuthorizationError(w, http.StatusForbidden)
			return
		}
		audience, err := catalogaudience.Resolve(identity, nil)
		if err != nil {
			writeAuthorizationError(w, http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(catalogaudience.WithContext(r.Context(), audience)))
	})
}

func writeAuthorizationError(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusForbidden {
		writeLoginError(w, status, "forbidden", "Accès interdit.")
		return
	}
	writeLoginError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
}

// 401 regroupe toutes les invalidités normales ; 500 désigne une panne technique.
// Les causes internes restent privées. Réutiliser le helper JSON de handler.go
// conserve le contrat d'erreur sans refactoriser Login.
func writeAuthenticationError(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusForbidden {
		writeLoginError(w, status, "csrf_invalid", "Vérification CSRF refusée.")
		return
	}
	if status == http.StatusUnauthorized {
		writeLoginError(w, status, "unauthorized", "Authentification requise.")
		return
	}
	writeLoginError(w, status, "internal_error", "Une erreur interne est survenue.")
}
