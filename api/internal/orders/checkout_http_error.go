package orders

import (
	"encoding/json"
	"errors"
	"net/http"
)

type checkoutErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type checkoutErrorEnvelope struct {
	Error checkoutErrorDTO `json:"error"`
}

func writeInvalidCheckoutRequest(w http.ResponseWriter) {
	writeCheckoutError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}

// writeCheckoutServiceError classe seulement des erreurs sentinelles publiques.
// Le texte et les causes techniques ne sont jamais sérialisés dans la réponse.
func writeCheckoutServiceError(w http.ResponseWriter, err error) {
	status, code, message := mapCheckoutError(err)
	writeCheckoutError(w, status, code, message)
}

func mapCheckoutError(err error) (int, string, string) {
	switch {
	case isCheckoutRequestError(err):
		return http.StatusBadRequest, "invalid_request", "Requête invalide."
	case errors.Is(err, ErrCustomerNotFound), errors.Is(err, ErrCustomerInactive),
		errors.Is(err, ErrCompanyInactive), errors.Is(err, ErrEmployeePermissionInactive),
		errors.Is(err, ErrEmployeePermissionNotFound), errors.Is(err, ErrInvalidCustomerRole):
		return http.StatusForbidden, "forbidden", "Opération non autorisée."
	case errors.Is(err, ErrCompanyNotFound), errors.Is(err, ErrProductNotFound):
		return http.StatusNotFound, "not_found", "Ressource introuvable."
	case errors.Is(err, ErrIdempotencyConflict), errors.Is(err, ErrProductInactive),
		errors.Is(err, ErrStockNotFound), errors.Is(err, ErrInsufficientStock):
		return http.StatusConflict, "conflict", "Conflit avec l'état actuel de la commande."
	case errors.Is(err, ErrCompanyShopClosed):
		return http.StatusConflict, "company_shop_closed", "Le Shop Company est actuellement fermé."
	case errors.Is(err, ErrIncompleteCustomerProfile), errors.Is(err, ErrIncompleteDeliveryAddress),
		errors.Is(err, ErrMinimumOrderAmount), errors.Is(err, ErrUnsupportedProductUnit),
		errors.Is(err, ErrInvalidPackageWeight):
		return http.StatusUnprocessableEntity, "unprocessable_order", "La commande ne peut pas être traitée."
	default:
		return http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue."
	}
}

func isCheckoutRequestError(err error) bool {
	return errors.Is(err, ErrInvalidIdempotencyKey) ||
		errors.Is(err, ErrEmptyOrderItems) ||
		errors.Is(err, ErrTooManyItems) ||
		errors.Is(err, ErrInvalidProductID) ||
		errors.Is(err, ErrDuplicateCheckoutProduct) ||
		errors.Is(err, ErrInvalidCheckoutCompany) ||
		errors.Is(err, ErrInvalidQuantitySyntax) ||
		errors.Is(err, ErrNonPositiveQuantity) ||
		errors.Is(err, ErrQuantityPrecision) ||
		errors.Is(err, ErrQuantityOutOfRange) ||
		errors.Is(err, ErrFractionalQuantity) ||
		errors.Is(err, errInvalidCheckoutHTTPID)
}

func writeCheckoutError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(checkoutErrorEnvelope{Error: checkoutErrorDTO{Code: code, Message: message}})
}
