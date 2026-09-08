package profile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"foodshop/api/internal/auth"
)

// Processor permet de tester la frontière HTTP sans PostgreSQL.
type Processor interface {
	Get(context.Context, Identity) (Profile, error)
}

type Handler struct{ service Processor }

func NewHandler(service Processor) *Handler { return &Handler{service: service} }

type profileDTO struct {
	CustomerNumber *string `json:"customer_number"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Email          string  `json:"email"`
	Phone          *string `json:"phone"`
	Address        *string `json:"address"`
	PostalCode     *string `json:"postal_code"`
	Locality       *string `json:"locality"`
	Country        *string `json:"country"`
}

type errorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error errorDTO `json:"error"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	result, err := h.service.Get(r.Context(), Identity{
		UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType,
	})
	switch {
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
		return
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Profil introuvable.")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger votre profil.")
		return
	}
	writeJSON(w, http.StatusOK, profileDTO{
		CustomerNumber: result.CustomerNumber,
		FirstName:      result.FirstName,
		LastName:       result.LastName,
		Email:          result.Email,
		Phone:          result.Phone,
		Address:        result.Address,
		PostalCode:     result.PostalCode,
		Locality:       result.Locality,
		Country:        result.Country,
	})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorDTO{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
