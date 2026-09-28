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
	checkout          CheckoutProcessor
	clientOrders      ClientOrderReader
	adminOrders       AdminOrderLister
	adminDetail       AdminOrderDetailFinder
	adminValidation   AdminOrderValidator
	adminEditor       AdminOrderEditor
	adminPayment      AdminOrderPaymentMarker
	adminPreparation  AdminOrderPreparationStarter
	adminDelivery     AdminOrderDeliveryStarter
	adminDelivered    AdminOrderDeliveredMarker
	adminCancellation AdminOrderCanceller
}

func (handler *Handler) WithAdminOrderCancellation(canceller AdminOrderCanceller) *Handler {
	handler.adminCancellation = canceller
	return handler
}

func (handler *Handler) WithAdminOrderDelivery(starter AdminOrderDeliveryStarter) *Handler {
	handler.adminDelivery = starter
	return handler
}

func (handler *Handler) WithAdminOrderDelivered(marker AdminOrderDeliveredMarker) *Handler {
	handler.adminDelivered = marker
	return handler
}

func (handler *Handler) WithAdminOrderPreparation(starter AdminOrderPreparationStarter) *Handler {
	handler.adminPreparation = starter
	return handler
}

func (handler *Handler) WithAdminOrderPayment(marker AdminOrderPaymentMarker) *Handler {
	handler.adminPayment = marker
	return handler
}

func (handler *Handler) WithAdminOrderEditor(editor AdminOrderEditor) *Handler {
	handler.adminEditor = editor
	return handler
}

// NewAdminHandler assemble toutes les capacités Admin sans élargir les petits
// contrats utilisés par Checkout et par les tests historiques.
func NewAdminHandler(checkout CheckoutProcessor, reader AdminOrderLister, validator AdminOrderValidator) *Handler {
	handler := NewHandler(checkout, reader)
	handler.adminValidation = validator
	return handler
}

func NewHandler(checkout CheckoutProcessor, adminOrders ...AdminOrderLister) *Handler {
	handler := &Handler{checkout: checkout}
	if len(adminOrders) > 0 {
		handler.adminOrders = adminOrders[0]
		if finder, ok := adminOrders[0].(AdminOrderDetailFinder); ok {
			handler.adminDetail = finder
		}
	}
	return handler
}

// Checkout traduit une requête HTTP déjà authentifiée par le Router. Les
// autorisations, l'idempotence métier, le catalogue et le stock restent au Service.
func (handler *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeCheckoutServiceError(w, ErrInvalidCheckoutIdentity)
		return
	}

	// La clé permet au client de répéter la même opération logique lorsqu'une
	// réponse se perd après le commit, sans créer volontairement une seconde Order.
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
