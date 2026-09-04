package auth

import (
	"errors"
	"net/http"
	"time"

	"foodshop/api/internal/sessions"
)

// Logout révoque sans valider préalablement la session : une session expirée
// ou déjà révoquée doit aussi permettre au navigateur de supprimer son cookie.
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
		err := h.sessions.Revoke(r.Context(), cookies[0].Value)
		// Un token malformé ne désigne aucune session utilisable : le nettoyage
		// reste un succès idempotent. Le service porte seul les règles du token.
		if err != nil && !errors.Is(err, sessions.ErrInvalidSessionToken) {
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
	w.WriteHeader(http.StatusNoContent)
}
