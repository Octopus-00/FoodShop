package orders

import (
	"errors"
	"net/http"

	"foodshop/api/internal/auth"
)

type adminStartPreparationRequestDTO struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

func (handler *Handler) StartAdminOrderPreparation(w http.ResponseWriter, r *http.Request) {
	orderID, ok := parseAdminOrderID(r.PathValue("id"))
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	var dto adminStartPreparationRequestDTO
	if !decodeAdminOrderEditJSON(w, r, &dto) {
		return
	}
	expected, ok := parseAdminExpectedUpdatedAt(dto.ExpectedUpdatedAt)
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.adminPreparation == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	err := handler.adminPreparation.StartOrderPreparation(r.Context(), identity.UserID, orderID, expected)
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrOrderNotFound):
		writeAdminOrdersError(w, http.StatusNotFound, "not_found", "Commande introuvable.")
	case errors.Is(err, ErrStaleOrder):
		writeAdminOrdersError(w, http.StatusConflict, "stale_order", "Cette commande a été modifiée entre-temps.")
	case errors.Is(err, ErrInvalidOrderTransition):
		writeAdminOrdersError(w, http.StatusConflict, "invalid_state", "Cette commande ne peut plus être mise en préparation.")
	case errors.Is(err, ErrMalformedOrder):
		writeAdminEditInvalid(w)
	default:
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}
