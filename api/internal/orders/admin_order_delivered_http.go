package orders

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"foodshop/api/internal/auth"
)

type adminMarkDeliveredRequestDTO struct {
	ExpectedUpdatedAt string                        `json:"expected_updated_at"`
	Packaging         optionalDeliveredPackagingDTO `json:"packaging"`
}

type optionalDeliveredPackagingDTO struct {
	Provided bool
	Items    []adminDeliveredPackagingDTO
}

type adminDeliveredPackagingDTO struct {
	PackagingTypeID string `json:"packaging_type_id"`
	// Les pointeurs distinguent le zéro valide d'une propriété absente ou null.
	DeliveredQuantity *int64 `json:"delivered_quantity"`
	ReturnedQuantity  *int64 `json:"returned_quantity"`
}

func (value *optionalDeliveredPackagingDTO) UnmarshalJSON(data []byte) error {
	value.Provided = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("packaging must not be null")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(&value.Items)
}

func (handler *Handler) MarkAdminOrderDelivered(w http.ResponseWriter, r *http.Request) {
	orderID, ok := parseAdminOrderID(r.PathValue("id"))
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	var dto adminMarkDeliveredRequestDTO
	if !decodeAdminOrderEditJSON(w, r, &dto) {
		return
	}
	expected, ok := parseAdminExpectedUpdatedAt(dto.ExpectedUpdatedAt)
	if !ok {
		writeAdminEditInvalid(w)
		return
	}
	packaging := make([]DeliveredPackaging, len(dto.Packaging.Items))
	for index, item := range dto.Packaging.Items {
		packagingTypeID, validID := parseAdminOrderID(item.PackagingTypeID)
		if !validID || item.DeliveredQuantity == nil || item.ReturnedQuantity == nil || *item.DeliveredQuantity < 0 || *item.ReturnedQuantity < 0 {
			writeAdminEditInvalid(w)
			return
		}
		packaging[index] = DeliveredPackaging{PackagingTypeID: packagingTypeID, DeliveredQuantity: *item.DeliveredQuantity, ReturnedQuantity: *item.ReturnedQuantity}
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.adminDelivered == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	err := handler.adminDelivered.MarkOrderDelivered(r.Context(), identity.UserID, orderID, AdminOrderDeliveredRequest{ExpectedUpdatedAt: expected, PackagingProvided: dto.Packaging.Provided, Packaging: packaging})
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrOrderNotFound):
		writeAdminOrdersError(w, http.StatusNotFound, "not_found", "Commande introuvable.")
	case errors.Is(err, ErrStaleOrder):
		writeAdminOrdersError(w, http.StatusConflict, "stale_order", "Cette commande a été modifiée entre-temps.")
	case errors.Is(err, ErrInvalidOrderTransition):
		writeAdminOrdersError(w, http.StatusConflict, "invalid_state", "Cette commande ne peut pas être marquée comme livrée.")
	case errors.Is(err, ErrMalformedOrder), errors.Is(err, ErrInvalidPackaging):
		writeAdminEditInvalid(w)
	default:
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}
