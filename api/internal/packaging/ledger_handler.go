package packaging

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
)

const maxManualMovementBody = 16 * 1024

type balanceItemDTO struct {
	PackagingTypeID string `json:"packaging_type_id"`
	Name            string `json:"name"`
	UnitValueCents  int32  `json:"unit_value_cents"`
	Active          bool   `json:"active"`
	SortOrder       int32  `json:"sort_order"`
	Balance         string `json:"balance"`
}

type movementDTO struct {
	ID                string  `json:"id"`
	PackagingTypeID   string  `json:"packaging_type_id"`
	PackagingTypeName string  `json:"packaging_type_name"`
	MovementType      string  `json:"movement_type"`
	QuantityDelta     string  `json:"quantity_delta"`
	OccurredAt        string  `json:"occurred_at"`
	OrderID           *string `json:"order_id"`
	Reason            *string `json:"reason"`
	CreatedByUserID   string  `json:"created_by_user_id"`
	CreatedAt         string  `json:"created_at"`
}

type createMovementDTO struct {
	PackagingTypeID string  `json:"packaging_type_id"`
	MovementType    string  `json:"movement_type"`
	Quantity        *int64  `json:"quantity"`
	QuantityDelta   *int64  `json:"quantity_delta"`
	OccurredAt      string  `json:"occurred_at"`
	Reason          *string `json:"reason"`
}

func (handler *Handler) Balance(w http.ResponseWriter, r *http.Request) {
	companyID, ok := parseCanonicalID(r.PathValue("companyId"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.ledger == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	items, err := handler.ledger.Balance(r.Context(), companyID)
	if errors.Is(err, ErrCompanyNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Société introuvable.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	dto := make([]balanceItemDTO, len(items))
	for index, item := range items {
		dto[index] = balanceItemDTO{PackagingTypeID: strconv.FormatInt(item.PackagingTypeID, 10), Name: item.Name, UnitValueCents: item.UnitValueCents, Active: item.Active, SortOrder: item.SortOrder, Balance: item.Balance}
	}
	writeJSON(w, http.StatusOK, struct {
		Items []balanceItemDTO `json:"items"`
	}{Items: dto})
}

func (handler *Handler) Movements(w http.ResponseWriter, r *http.Request) {
	companyID, ok := parseCanonicalID(r.PathValue("companyId"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.ledger == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	items, err := handler.ledger.History(r.Context(), companyID)
	if errors.Is(err, ErrCompanyNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Société introuvable.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	dto := make([]movementDTO, len(items))
	for index, item := range items {
		dto[index] = toMovementDTO(item)
	}
	writeJSON(w, http.StatusOK, struct {
		Items []movementDTO `json:"items"`
	}{Items: dto})
}

func (handler *Handler) CreateMovement(w http.ResponseWriter, r *http.Request) {
	companyID, ok := parseCanonicalID(r.PathValue("companyId"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	var dto createMovementDTO
	if !decodeMovementJSON(w, r, &dto) {
		return
	}
	packagingTypeID, validType := parseCanonicalID(dto.PackagingTypeID)
	occurredAt, timeErr := time.Parse(time.RFC3339Nano, dto.OccurredAt)
	validQuantities := (dto.MovementType == string(MovementReturn) && dto.Quantity != nil && dto.QuantityDelta == nil) ||
		((dto.MovementType == string(MovementAdjustment) || dto.MovementType == string(MovementOpeningBalance)) && dto.Quantity == nil && dto.QuantityDelta != nil)
	if !validType || timeErr != nil || dto.Reason == nil || !validQuantities {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	identity, hasIdentity := auth.IdentityFromContext(r.Context())
	if !hasIdentity || handler.ledger == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	result, err := handler.ledger.Create(r.Context(), identity.UserID, companyID, CreateMovementInput{
		PackagingTypeID: packagingTypeID, MovementType: MovementType(dto.MovementType), Quantity: dto.Quantity,
		QuantityDelta: dto.QuantityDelta, OccurredAt: occurredAt, Reason: *dto.Reason,
	})
	switch {
	case errors.Is(err, ErrInvalidMovement):
		writeError(w, http.StatusBadRequest, "invalid_request", "Mouvement invalide.")
	case errors.Is(err, ErrCompanyNotFound), errors.Is(err, ErrPackagingTypeAbsent):
		writeError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrCompanyInactive):
		writeError(w, http.StatusConflict, "company_inactive", "La société est inactive.")
	case errors.Is(err, ErrOpeningBalanceSet):
		writeError(w, http.StatusConflict, "opening_balance_exists", "Un solde initial existe déjà.")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	default:
		writeJSON(w, http.StatusCreated, struct {
			Movement movementDTO `json:"movement"`
			Balance  string      `json:"balance"`
		}{Movement: toMovementDTO(result.Movement), Balance: result.Balance})
	}
}

func toMovementDTO(item Movement) movementDTO {
	var orderID *string
	if item.OrderID != nil {
		formatted := strconv.FormatInt(*item.OrderID, 10)
		orderID = &formatted
	}
	return movementDTO{
		ID: strconv.FormatInt(item.ID, 10), PackagingTypeID: strconv.FormatInt(item.PackagingTypeID, 10),
		PackagingTypeName: item.PackagingTypeName, MovementType: string(item.MovementType), QuantityDelta: item.QuantityDelta,
		OccurredAt: item.OccurredAt.UTC().Format(time.RFC3339Nano), OrderID: orderID, Reason: item.Reason,
		CreatedByUserID: strconv.FormatInt(item.CreatedByUserID, 10), CreatedAt: item.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func parseCanonicalID(value string) (int64, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func decodeMovementJSON(w http.ResponseWriter, r *http.Request, destination *createMovementDTO) bool {
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isJSONContentType(contentTypes[0]) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxManualMovementBody+1))
	if len(payload) > maxManualMovementBody {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' || rejectDuplicateKeys(json.NewDecoder(bytes.NewReader(payload))) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func rejectDuplicateKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}
	if delimiter == '{' {
		seen := map[string]struct{}{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid JSON key")
			}
			if _, duplicate := seen[key]; duplicate {
				return errors.New("duplicate JSON key")
			}
			seen[key] = struct{}{}
			if err := rejectDuplicateKeys(decoder); err != nil {
				return err
			}
		}
	} else if delimiter == '[' {
		for decoder.More() {
			if err := rejectDuplicateKeys(decoder); err != nil {
				return err
			}
		}
	} else {
		return errors.New("invalid JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}

func isJSONContentType(value string) bool {
	mediaType, parameters, err := mime.ParseMediaType(value)
	return err == nil && mediaType == "application/json" && (len(parameters) == 0 || (len(parameters) == 1 && parameters["charset"] == "utf-8"))
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
