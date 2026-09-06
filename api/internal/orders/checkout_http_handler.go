package orders

import (
	"context"
	"encoding/json"
	"net/http"

	"foodshop/api/internal/auth"
)

// CheckoutProcessor est le contrat minimal entre la frontière HTTP et le
// Service Checkout. *CheckoutService le satisfait implicitement.
type CheckoutProcessor interface {
	Checkout(context.Context, CheckoutIdentity, CheckoutRequest) (OrderDetail, error)
}

type Handler struct {
	checkout CheckoutProcessor
}

func NewHandler(checkout CheckoutProcessor) *Handler {
	return &Handler{checkout: checkout}
}

// Checkout traduit une requête HTTP déjà authentifiée par le Router. Les
// autorisations, l'idempotence métier, le catalogue et le stock restent au Service.
func (handler *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeCheckoutServiceError(w, ErrInvalidCheckoutIdentity)
		return
	}

	idempotencyKey, err := readCheckoutIdempotencyKey(r)
	if err != nil {
		writeInvalidCheckoutRequest(w)
		return
	}

	var dto checkoutRequestDTO
	if !decodeCheckoutRequest(w, r, &dto) {
		return
	}
	request, err := checkoutRequestFromDTO(dto, idempotencyKey)
	if err != nil {
		writeCheckoutServiceError(w, err)
		return
	}

	detail, err := handler.checkout.Checkout(r.Context(), CheckoutIdentity{
		UserID:       identity.UserID,
		Role:         identity.Role,
		CustomerType: identity.CustomerType,
	}, request)
	if err != nil {
		writeCheckoutServiceError(w, err)
		return
	}

	writeCheckoutJSON(w, http.StatusOK, checkoutResponseFromOrderDetail(detail))
}

// Les DTO Checkout ne contiennent que des types toujours encodables. Comme les
// autres handlers FoodShop, une erreur d'écriture après les headers est ignorée :
// une réponse partiellement envoyée ne peut plus être remplacée proprement.
func writeCheckoutJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
