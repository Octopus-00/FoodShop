package orders

import (
	"errors"
	"net/http"

	"foodshop/api/internal/auth"
)

type adminCancelOrderRequestDTO struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

func (handler *Handler) CancelAdminOrder(w http.ResponseWriter, r *http.Request) {
	orderID, ok := parseAdminOrderID(r.PathValue("id"))
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	var dto adminCancelOrderRequestDTO
	if !decodeAdminOrderEditJSON(w, r, &dto) {
		return
	}
	expected, ok := parseAdminExpectedUpdatedAt(dto.ExpectedUpdatedAt)
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.adminCancellation == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	err := handler.adminCancellation.CancelOrder(r.Context(), identity.UserID, orderID, expected)
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrOrderNotFound):
		writeAdminOrdersError(w, http.StatusNotFound, "not_found", "Commande introuvable.")
	case errors.Is(err, ErrStaleOrder):
		writeAdminOrdersError(w, http.StatusConflict, "stale_order", "Cette commande a été modifiée entre-temps.")
	case errors.Is(err, ErrOrderAlreadyCancelled):
		writeAdminOrdersError(w, http.StatusConflict, "already_cancelled", "Cette commande est déjà annulée.")
	case errors.Is(err, ErrCancellationPaymentState):
		writeAdminOrdersError(w, http.StatusConflict, "payment_incompatible", "L'état du paiement interdit cette annulation.")
	case errors.Is(err, ErrInvalidOrderTransition):
		writeAdminOrdersError(w, http.StatusConflict, "invalid_state", "Cette commande ne peut pas être annulée.")
	case errors.Is(err, ErrMalformedOrder):
		writeAdminEditInvalid(w)
	default:
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}
