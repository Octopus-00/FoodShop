package orders

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
)

type adminAddOrderItemRequestDTO struct {
	ProductID         string `json:"product_id"`
	Quantity          string `json:"quantity"`
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

type adminUpdateOrderItemRequestDTO struct {
	Quantity          string `json:"quantity"`
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

type adminRemoveOrderItemRequestDTO struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

func (handler *Handler) AddAdminOrderItem(w http.ResponseWriter, r *http.Request) {
	orderID, ok := parseAdminOrderID(r.PathValue("id"))
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	var dto adminAddOrderItemRequestDTO
	if !decodeAdminOrderEditJSON(w, r, &dto) {
		return
	}
	productID, ok := parseAdminOrderID(dto.ProductID)
	expected, validTime := parseAdminExpectedUpdatedAt(dto.ExpectedUpdatedAt)
	if !ok || !validTime {
		writeAdminEditInvalid(w)
		return
	}
	handler.runAdminOrderEdit(w, r, func(actorID int64) (OrderDetail, error) {
		return handler.adminEditor.AddOrderItem(r.Context(), actorID, orderID, productID, dto.Quantity, expected)
	})
}

func (handler *Handler) UpdateAdminOrderItem(w http.ResponseWriter, r *http.Request) {
	orderID, orderOK := parseAdminOrderID(r.PathValue("id"))
	itemID, itemOK := parseAdminOrderID(r.PathValue("itemID"))
	var dto adminUpdateOrderItemRequestDTO
	if !orderOK || !itemOK {
		writeAdminEditInvalid(w)
		return
	}
	if !decodeAdminOrderEditJSON(w, r, &dto) {
		return
	}
	expected, ok := parseAdminExpectedUpdatedAt(dto.ExpectedUpdatedAt)
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	handler.runAdminOrderEdit(w, r, func(actorID int64) (OrderDetail, error) {
		return handler.adminEditor.UpdateOrderItem(r.Context(), actorID, orderID, itemID, dto.Quantity, expected)
	})
}

func (handler *Handler) RemoveAdminOrderItem(w http.ResponseWriter, r *http.Request) {
	orderID, orderOK := parseAdminOrderID(r.PathValue("id"))
	itemID, itemOK := parseAdminOrderID(r.PathValue("itemID"))
	var dto adminRemoveOrderItemRequestDTO
	if !orderOK || !itemOK {
		writeAdminEditInvalid(w)
		return
	}
	if !decodeAdminOrderEditJSON(w, r, &dto) {
		return
	}
	expected, ok := parseAdminExpectedUpdatedAt(dto.ExpectedUpdatedAt)
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	handler.runAdminOrderEdit(w, r, func(actorID int64) (OrderDetail, error) {
		return handler.adminEditor.RemoveOrderItem(r.Context(), actorID, orderID, itemID, expected)
	})
}

func (handler *Handler) runAdminOrderEdit(w http.ResponseWriter, r *http.Request, edit func(int64) (OrderDetail, error)) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.adminEditor == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	detail, err := edit(identity.UserID)
	switch {
	case err == nil:
		if detail.Order.CustomerType == nil {
			writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
		writeCheckoutJSON(w, http.StatusOK, adminOrderDetailFromDomain(detail))
	case errors.Is(err, ErrOrderNotFound), errors.Is(err, ErrOrderItemNotFound), errors.Is(err, ErrProductNotFound):
		writeAdminOrdersError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrStaleOrder):
		writeAdminOrdersError(w, http.StatusConflict, "stale_order", "Cette commande a été modifiée entre-temps.")
	case errors.Is(err, ErrInvalidOrderTransition):
		writeAdminOrdersError(w, http.StatusConflict, "invalid_state", "Cette commande ne peut plus être modifiée.")
	case errors.Is(err, ErrDuplicateOrderProduct):
		writeAdminOrdersError(w, http.StatusConflict, "duplicate_product", "Ce produit est déjà présent dans la commande.")
	case errors.Is(err, ErrProductInactive):
		writeAdminOrdersError(w, http.StatusConflict, "product_unavailable", "Ce produit n’est plus disponible.")
	case errors.Is(err, ErrInsufficientStock), errors.Is(err, ErrStockNotFound):
		writeAdminOrdersError(w, http.StatusConflict, "insufficient_stock", "Stock insuffisant pour cette quantité.")
	case errors.Is(err, ErrLastOrderItem):
		writeAdminOrdersError(w, http.StatusUnprocessableEntity, "last_item", "La dernière ligne ne peut pas être retirée.")
	case errors.Is(err, ErrTooManyItems):
		writeAdminOrdersError(w, http.StatusUnprocessableEntity, "too_many_items", "La commande contient trop de lignes.")
	case errors.Is(err, ErrInvalidQuantitySyntax), errors.Is(err, ErrNonPositiveQuantity), errors.Is(err, ErrQuantityPrecision), errors.Is(err, ErrQuantityOutOfRange), errors.Is(err, ErrFractionalQuantity), errors.Is(err, ErrUnknownUnit):
		writeAdminOrdersError(w, http.StatusUnprocessableEntity, "invalid_quantity", "Quantité invalide.")
	default:
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func decodeAdminOrderEditJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isCheckoutJSONContentType(contentTypes[0]) {
		writeAdminOrdersError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCheckoutBody+1))
	if len(payload) > maxCheckoutBody {
		writeAdminOrdersError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeAdminEditInvalid(w)
		return false
	}
	if err := rejectDuplicateCheckoutJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeAdminEditInvalid(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAdminEditInvalid(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeAdminEditInvalid(w)
		return false
	}
	return true
}

func parseAdminExpectedUpdatedAt(value string) (time.Time, bool) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	return parsed, err == nil && value != ""
}

func writeAdminEditInvalid(w http.ResponseWriter) {
	writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}
