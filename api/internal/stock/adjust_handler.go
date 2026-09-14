package stock

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"foodshop/api/internal/auth"
)

const maxAdjustmentBody = 4 * 1024

type adjustmentRequestDTO struct {
	Quantity         string  `json:"quantity"`
	ExpectedQuantity *string `json:"expected_quantity"`
	MovementType     string  `json:"movement_type"`
}

type adjustmentResponseDTO struct {
	ProductID    string  `json:"product_id"`
	Quantity     *string `json:"quantity"`
	MinimumStock string  `json:"minimum_stock"`
	Critical     bool    `json:"critical"`
}

func (handler *Handler) Adjust(w http.ResponseWriter, r *http.Request) {
	productID, ok := parseProductID(r.PathValue("productID"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	request, ok := decodeAdjustmentRequest(w, r)
	if !ok {
		return
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.adjuster == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	item, err := handler.adjuster.AdjustStock(r.Context(), identity.UserID, productID, request.Quantity, request.ExpectedQuantity, request.MovementType)
	switch {
	case errors.Is(err, ErrInvalidQuantity):
		writeError(w, http.StatusUnprocessableEntity, "invalid_quantity", "Quantité invalide.")
		return
	case errors.Is(err, ErrInvalidMovementType):
		writeError(w, http.StatusUnprocessableEntity, "invalid_movement_type", "Motif de mouvement invalide.")
		return
	case errors.Is(err, ErrInvalidDirection):
		writeError(w, http.StatusUnprocessableEntity, "invalid_movement_direction", "Le motif ne correspond pas à la variation de stock.")
		return
	case errors.Is(err, ErrProductNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Produit introuvable.")
		return
	case errors.Is(err, ErrStockConflict):
		writeError(w, http.StatusConflict, "conflict", "Le stock a été modifié entre-temps.")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(adjustmentResponseDTO{strconv.FormatInt(item.ProductID, 10), item.Quantity, item.MinimumStock, item.Critical})
}

func parseProductID(value string) (int64, bool) {
	if value == "" || value[0] == '0' {
		return 0, false
	}
	for index := range value {
		if value[index] < '0' || value[index] > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	return parsed, err == nil && parsed > 0
}

func decodeAdjustmentRequest(w http.ResponseWriter, r *http.Request) (adjustmentRequestDTO, bool) {
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" || (len(parameters) > 0 && (len(parameters) != 1 || !strings.EqualFold(parameters["charset"], "utf-8"))) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return adjustmentRequestDTO{}, false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxAdjustmentBody+1))
	if err != nil || len(payload) > maxAdjustmentBody || !utf8.Valid(payload) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return adjustmentRequestDTO{}, false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return adjustmentRequestDTO{}, false
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, keyOK := keyToken.(string)
		if err != nil || !keyOK || (key != "quantity" && key != "expected_quantity" && key != "movement_type") {
			writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
			return adjustmentRequestDTO{}, false
		}
		if _, duplicate := fields[key]; duplicate {
			writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
			return adjustmentRequestDTO{}, false
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
			return adjustmentRequestDTO{}, false
		}
		fields[key] = raw
	}
	if _, err = decoder.Token(); err != nil || len(fields) != 3 {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return adjustmentRequestDTO{}, false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return adjustmentRequestDTO{}, false
	}
	var request adjustmentRequestDTO
	if err := json.Unmarshal(fields["quantity"], &request.Quantity); err != nil || request.Quantity == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return adjustmentRequestDTO{}, false
	}
	if string(fields["expected_quantity"]) != "null" {
		var expected string
		if err := json.Unmarshal(fields["expected_quantity"], &expected); err != nil || expected == "" {
			writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
			return adjustmentRequestDTO{}, false
		}
		request.ExpectedQuantity = &expected
	}
	if err := json.Unmarshal(fields["movement_type"], &request.MovementType); err != nil || request.MovementType == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return adjustmentRequestDTO{}, false
	}
	return request, true
}
