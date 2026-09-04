package auth

import (
	"errors"
	"net/http"
	"time"

	"foodshop/api/internal/sessions"
)

// Logout révoque sans valider préalablement la session : une session expirée
// ou déjà révoquée doit aussi permettre au navigateur de supprimer ses cookies.
// Aucun middleware normal ni Touch : seul RevokeWithCSRF décide de la révocation.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cookies := r.CookiesNamed(h.cookie.Name())
	if len(cookies) > 1 {
		// Même identiques, les doublons sont ambigus : ne choisir aucun token.
		w.Header().Set("Content-Type", "application/json")
		writeLoginError(w, http.StatusBadRequest, "invalid_request", "Requête de déconnexion invalide.")
		return
	}
	if len(cookies) == 1 && cookies[0].Value != "" {
		err := h.sessions.RevokeWithCSRF(r.Context(), cookies[0].Value, csrfHeaderToken(r))
		// Un token malformé ne désigne aucune session utilisable : le nettoyage
		// reste un succès idempotent. Le service porte seul les règles du token.
		if errors.Is(err, sessions.ErrInvalidCSRFToken) {
			// Une session connue exige son secret CSRF : aucun nettoyage après refus.
			writeAuthenticationError(w, http.StatusForbidden)
			return
		}
		// Une session inconnue permet aussi le nettoyage, même sans header CSRF.
		if err != nil && !errors.Is(err, sessions.ErrInvalidSessionToken) && !errors.Is(err, sessions.ErrSessionNotFound) {
			// Garder le cookie permet de réessayer : la révocation serveur n'est
			// pas confirmée, donc aucun cookie de suppression ni faux succès.
			w.Header().Set("Content-Type", "application/json")
			writeLoginError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
	}
	// Les attributs ciblent le cookie de Login. MaxAge négatif produit Max-Age=0
	// sur le réseau ; la date passée est fixe et la valeur ne contient aucun token.
	http.SetCookie(w, &http.Cookie{
		Name: h.cookie.Name(), Value: "", Path: "/", HttpOnly: true,
		Secure: !h.cookie.LocalHTTP, SameSite: http.SameSiteLaxMode,
		Domain: "", MaxAge: -1, Expires: time.Unix(1, 0).UTC(),
	})
	// Supprimer les deux cookies ensemble évite de conserver le secret CSRF
	// associé à la session quittée. Lui seul reste lisible par JavaScript.
	http.SetCookie(w, &http.Cookie{
		Name: h.cookie.CSRFName(), Value: "", Path: "/", HttpOnly: false,
		Secure: !h.cookie.LocalHTTP, SameSite: http.SameSiteLaxMode,
		Domain: "", MaxAge: -1, Expires: time.Unix(1, 0).UTC(),
	})
	w.WriteHeader(http.StatusNoContent)
}
