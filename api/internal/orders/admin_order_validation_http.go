package orders

import (
	"errors"
	"io"
	"net/http"

	"foodshop/api/internal/auth"
)

func (handler *Handler) ValidateAdminOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAdminOrderID(r.PathValue("id"))
	if !ok {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.adminValidation == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1))
	if err != nil || len(body) != 0 {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	err = handler.adminValidation.ValidateOrder(r.Context(), identity.UserID, id)
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrOrderNotFound):
		writeAdminOrdersError(w, http.StatusNotFound, "not_found", "Commande introuvable.")
	case errors.Is(err, ErrInsufficientStock), errors.Is(err, ErrStockNotFound):
		writeAdminOrdersError(w, http.StatusConflict, "insufficient_stock", "Stock insuffisant pour valider cette commande.")
	case errors.Is(err, ErrProductInactive), errors.Is(err, ErrProductNotFound):
		writeAdminOrdersError(w, http.StatusConflict, "product_unavailable", "Un produit de la commande n’est plus disponible.")
	case errors.Is(err, ErrMinimumOrderAmount):
		writeAdminOrdersError(w, http.StatusUnprocessableEntity, "minimum_order_amount", "Le minimum de commande n’est pas atteint.")
	case isAdminValidationConflict(err):
		writeAdminOrdersError(w, http.StatusConflict, "invalid_transition", "Cette commande a déjà été traitée.")
	default:
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}
