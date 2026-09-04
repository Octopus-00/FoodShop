package auth

import (
	"net/http"
	"strconv"
)

// meUser est le DTO public : ses tags fixent les quatre champs JSON autorisés.
// Il reste séparé de sessions.Identity pour maîtriser le contrat HTTP même si
// l'identité interne évolue. Les noms minuscules rendent ces types privés au package.
type meUser struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	CustomerType string `json:"customer_type"`
}

type meResponse struct {
	User meUser `json:"user"`
}

// Me expose l'identité que RequireAuthentication (middleware.go) a placée dans
// context.Context après validation de la session. Il ne relit volontairement
// ni cookie ni base de données et n'appelle aucun service d'authentification.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	// Définir les headers avant le statut couvre aussi l'erreur défensive.
	// no-store demande aux caches de ne pas conserver cette identité authentifiée.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")

	identity, ok := IdentityFromContext(r.Context())
	if !ok {
		// Une identité absente ou de mauvais type signale une incohérence interne :
		// le middleware doit avoir filtré les requêtes non authentifiées en amont.
		writeLoginError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}

	// FormatInt convertit l'int64 en chaîne décimale (base 10), comme dans Login.
	// Cela préserve les grands identifiants dans les clients JavaScript.
	// Les helpers JSON de handler.go sont réutilisés sans changer le contrat Login.
	writeLoginJSON(w, http.StatusOK, meResponse{User: meUser{
		ID:           strconv.FormatInt(identity.UserID, 10),
		Email:        identity.Email,
		Role:         identity.Role,
		CustomerType: identity.CustomerType,
	}})
}
