package catalog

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

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
)

const maxCartValidationBody = 16 * 1024

type cartValidationRequestDTO struct {
	Items []cartValidationItemDTO `json:"items"`
}

type cartValidationItemDTO struct {
	ProductID string `json:"product_id"`
	Quantity  string `json:"quantity"`
}

type cartValidationResponseDTO struct {
	Items                 []catalogProductDTO `json:"items"`
	UnavailableProductIDs []string            `json:"unavailable_product_ids"`
}

func (dto *cartValidationRequestDTO) UnmarshalJSON(data []byte) error {
	type wire cartValidationRequestDTO
	if err := rejectUnknownCartFields(data, "items"); err != nil {
		return err
	}
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*dto = cartValidationRequestDTO(decoded)
	return nil
}

func (dto *cartValidationItemDTO) UnmarshalJSON(data []byte) error {
	type wire cartValidationItemDTO
	if err := rejectUnknownCartFields(data, "product_id", "quantity"); err != nil {
		return err
	}
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*dto = cartValidationItemDTO(decoded)
	return nil
}

func (h *Handler) ValidateCart(w http.ResponseWriter, r *http.Request) {
	setCatalogJSONHeaders(w)
	query := r.URL.Query()
	if !onlyOptionalCompanyContext(query) {
		writeCatalogInvalidRequest(w)
		return
	}
	var dto cartValidationRequestDTO
	if !decodeCartValidationRequest(w, r, &dto) {
		return
	}
	requested, err := cartValidationItemsFromDTO(dto)
	if err != nil {
		writeCatalogInvalidRequest(w)
		return
	}
	audience, ok := catalogaudience.FromContext(r.Context())
	if !ok || h.cartValidation == nil {
		writeCatalogInternalError(w)
		return
	}
	result, err := h.cartValidation.ValidateCart(r.Context(), audience, requested)
	if errors.Is(err, ErrInvalidCartValidation) {
		writeCatalogInvalidRequest(w)
		return
	}
	if err != nil {
		writeCatalogInternalError(w)
		return
	}
	items := make([]catalogProductDTO, len(result.Items))
	for index, product := range result.Items {
		items[index], err = toCatalogProductDTO(product, queryCompanyID(query))
		if err != nil {
			writeCatalogInternalError(w)
			return
		}
	}
	unavailable := make([]string, len(result.UnavailableProductIDs))
	for index, id := range result.UnavailableProductIDs {
		unavailable[index] = strconv.FormatInt(id, 10)
	}
	writeCatalogJSON(w, http.StatusOK, cartValidationResponseDTO{
		Items: items, UnavailableProductIDs: unavailable,
	})
}

func cartValidationItemsFromDTO(dto cartValidationRequestDTO) ([]CartValidationItem, error) {
	if len(dto.Items) == 0 || len(dto.Items) > maxCartValidationItems {
		return nil, ErrInvalidCartValidation
	}
	items := make([]CartValidationItem, len(dto.Items))
	seen := make(map[int64]struct{}, len(dto.Items))
	for index, item := range dto.Items {
		productID, ok := parseCatalogID(item.ProductID)
		if !ok {
			return nil, ErrInvalidCartValidation
		}
		if _, duplicate := seen[productID]; duplicate {
			return nil, ErrInvalidCartValidation
		}
		seen[productID] = struct{}{}
		quantity, err := orders.ParseQuantity(item.Quantity)
		if err != nil {
			return nil, ErrInvalidCartValidation
		}
		items[index] = CartValidationItem{ProductID: productID, Quantity: quantity}
	}
	return items, nil
}

func decodeCartValidationRequest(w http.ResponseWriter, r *http.Request, destination *cartValidationRequestDTO) bool {
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isCartValidationJSON(contentTypes[0]) {
		writeCatalogError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCartValidationBody+1))
	if len(payload) > maxCartValidationBody {
		writeCatalogError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeCatalogInvalidRequest(w)
		return false
	}
	if err := rejectDuplicateCartFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeCatalogInvalidRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeCatalogInvalidRequest(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeCatalogInvalidRequest(w)
		return false
	}
	return true
}

func isCartValidationJSON(value string) bool {
	mediaType, parameters, err := mime.ParseMediaType(value)
	if err != nil || mediaType != "application/json" {
		return false
	}
	if len(parameters) == 0 {
		return true
	}
	charset, ok := parameters["charset"]
	return len(parameters) == 1 && ok && strings.EqualFold(charset, "utf-8")
}

func rejectUnknownCartFields(data []byte, allowed ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	known := make(map[string]struct{}, len(allowed))
	for _, field := range allowed {
		known[field] = struct{}{}
	}
	for field := range fields {
		if _, ok := known[field]; !ok {
			return errors.New("unknown cart validation field")
		}
	}
	return nil
}

func rejectDuplicateCartFields(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid cart validation object key")
			}
			if _, duplicate := seen[key]; duplicate {
				return errors.New("duplicate cart validation field")
			}
			seen[key] = struct{}{}
			if err := rejectDuplicateCartFields(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := rejectDuplicateCartFields(decoder); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid cart validation delimiter")
	}
	_, err = decoder.Token()
	return err
}
