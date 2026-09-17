package promotions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// PromotionService maintient le Handler à la frontière HTTP : il ne connaît ni
// PostgreSQL, ni Repository, ni calcul métier de l'état effective.
type PromotionService interface {
	GetByProductID(context.Context, int64) (PromotionState, error)
	Upsert(context.Context, UpsertInput) (PromotionState, error)
	DeleteByProductID(context.Context, int64) error
}

// Authentification, CSRF et rôle sont composés par le Router avant ce Handler ;
// les garder hors du protocole Promotions évite de dupliquer ces contrôles.
type Handler struct {
	service PromotionService
	admin   AdminPromotionService
}

func NewHandler(service PromotionService) *Handler { return &Handler{service: service} }

// Les BIGINT sont des strings JSON pour préserver leur précision en JavaScript.
// Effective est seulement sérialisé : sa valeur vient exclusivement du Service.
type promotionDTO struct {
	ID              string  `json:"id"`
	ProductID       string  `json:"product_id"`
	PriceCents      int32   `json:"price_cents"`
	MinimumQuantity *int32  `json:"minimum_quantity"`
	Active          bool    `json:"active"`
	StartsAt        *string `json:"starts_at"`
	EndsAt          *string `json:"ends_at"`
	Effective       bool    `json:"effective"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

type promotionEnvelope struct {
	Promotion promotionDTO `json:"promotion"`
}

// nullableTimestampField distingue trois états : propriété absente, null et
// string. PUT exige la propriété, mais null reste une valeur métier valable.
type nullableTimestampField struct {
	Present bool
	Value   *string
}

// nullableInt32Field distingue propriété absente, null et entier JSON. Le
// décodage int32 refuse fractions, strings et dépassements sans troncature.
type nullableInt32Field struct {
	Present bool
	Value   *int32
}

func (field *nullableInt32Field) UnmarshalJSON(data []byte) error {
	field.Present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		field.Value = nil
		return nil
	}
	var value int32
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	field.Value = &value
	return nil
}

func (f *nullableTimestampField) UnmarshalJSON(data []byte) error {
	f.Present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.Value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	f.Value = &value
	return nil
}

// Les propriétés forment un remplacement complet. ProductID vient du
// chemin uniquement ; les champs DB et effective sont refusés comme inconnus.
type upsertPromotionRequest struct {
	PriceCents      *int32                 `json:"price_cents"`
	MinimumQuantity nullableInt32Field     `json:"minimum_quantity"`
	Active          *bool                  `json:"active"`
	StartsAt        nullableTimestampField `json:"starts_at"`
	EndsAt          nullableTimestampField `json:"ends_at"`
}

type promotionErrorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type promotionErrorEnvelope struct {
	Error promotionErrorDTO `json:"error"`
}

const maxPromotionBody = 16 * 1024

func (h *Handler) GetByProductID(w http.ResponseWriter, r *http.Request) {
	setPromotionJSONHeaders(w)
	productID, ok := parsePromotionID(r.PathValue("id"))
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	state, err := h.service.GetByProductID(r.Context(), productID)
	if err != nil {
		writePromotionServiceError(w, err)
		return
	}
	writePromotionJSON(w, http.StatusOK, promotionEnvelope{Promotion: toPromotionDTO(state)})
}

func (h *Handler) Upsert(w http.ResponseWriter, r *http.Request) {
	setPromotionJSONHeaders(w)
	productID, ok := parsePromotionID(r.PathValue("id"))
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	var request upsertPromotionRequest
	if !decodePromotionJSON(w, r, &request) {
		return
	}
	if request.PriceCents == nil || request.Active == nil || !request.StartsAt.Present || !request.EndsAt.Present {
		writeInvalidPromotionRequest(w)
		return
	}
	startsAt, ok := parseNullablePromotionTime(request.StartsAt)
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	endsAt, ok := parseNullablePromotionTime(request.EndsAt)
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	state, err := h.service.Upsert(r.Context(), UpsertInput{ProductID: productID,
		PromotionalPriceCents: *request.PriceCents, MinimumQuantity: request.MinimumQuantity.Value,
		StartsAt: startsAt, EndsAt: endsAt, Active: *request.Active})
	if err != nil {
		writePromotionServiceError(w, err)
		return
	}
	writePromotionJSON(w, http.StatusOK, promotionEnvelope{Promotion: toPromotionDTO(state)})
}

// DeleteByProductID suit les autres DELETE FoodShop : il ignore le body et son
// Content-Type, puis délègue l'id du chemin sans lecture Product directe.
func (h *Handler) DeleteByProductID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	productID, ok := parsePromotionID(r.PathValue("id"))
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	if err := h.service.DeleteByProductID(r.Context(), productID); err != nil {
		writePromotionServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodePromotionJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writePromotionError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxPromotionBody+1))
	if len(payload) > maxPromotionBody {
		writePromotionError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeInvalidPromotionRequest(w)
		return false
	}
	if err := rejectDuplicatePromotionJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeInvalidPromotionRequest(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeInvalidPromotionRequest(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeInvalidPromotionRequest(w)
		return false
	}
	return true
}

// encoding/json conserve normalement la dernière occurrence d'une propriété.
// Refuser les doublons évite qu'une mutation Promotions ait deux lectures
// possibles entre un intermédiaire HTTP et FoodShop.
func rejectDuplicatePromotionJSONFields(decoder *json.Decoder) error {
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
				return errors.New("invalid promotion JSON object key")
			}
			if _, exists := seen[key]; exists {
				return errors.New("duplicate promotion JSON field")
			}
			seen[key] = struct{}{}
			if err := rejectDuplicatePromotionJSONFields(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := rejectDuplicatePromotionJSONFields(decoder); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid promotion JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}

func parsePromotionID(value string) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func parseNullablePromotionTime(field nullableTimestampField) (*time.Time, bool) {
	if field.Value == nil {
		return nil, true
	}
	value, ok := parsePromotionTime(*field.Value)
	if !ok {
		return nil, false
	}
	return &value, true
}

var promotionTimePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$`)

// La forme lexicale interdit notamment l'heure locale sans zone et la virgule
// acceptée comme extension par le parseur Go. time.Parse valide ensuite la date.
func parsePromotionTime(value string) (time.Time, bool) {
	if !promotionTimePattern.MatchString(value) {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	tIndex := strings.IndexByte(value, 'T')
	if tIndex < 0 {
		return time.Time{}, false
	}
	timePart := value[tIndex+1:]
	if strings.HasSuffix(timePart, "Z") {
		return parsed, true
	}
	offsetIndex := strings.LastIndexAny(timePart, "+-")
	if offsetIndex < 0 {
		return time.Time{}, false
	}
	offset := timePart[offsetIndex:]
	if len(offset) != 6 || offset[3] != ':' {
		return time.Time{}, false
	}
	hours, hoursErr := strconv.Atoi(offset[1:3])
	minutes, minutesErr := strconv.Atoi(offset[4:6])
	return parsed, hoursErr == nil && minutesErr == nil && hours <= 23 && minutes <= 59
}

func toPromotionDTO(state PromotionState) promotionDTO {
	promotion := state.Promotion
	return promotionDTO{
		ID: strconv.FormatInt(promotion.ID, 10), ProductID: strconv.FormatInt(promotion.ProductID, 10),
		PriceCents: promotion.PromotionalPriceCents, MinimumQuantity: promotion.MinimumQuantity,
		Active: promotion.Active, StartsAt: formatPromotionTime(promotion.StartsAt), EndsAt: formatPromotionTime(promotion.EndsAt),
		Effective: state.Effective, CreatedAt: promotion.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: promotion.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// PostgreSQL TIMESTAMPTZ représente un instant, pas l'orthographe de l'offset
// reçu. La réponse UTC est stable et désigne exactement le même instant.
func formatPromotionTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func writePromotionServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidPromotion):
		writeInvalidPromotionRequest(w)
	case errors.Is(err, ErrProductNotFound), errors.Is(err, ErrPromotionNotFound):
		writePromotionError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrPromotionPriceConflict):
		writePromotionError(w, http.StatusConflict, "conflict", "Conflit avec l'état actuel de la ressource.")
	default:
		writePromotionError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func setPromotionJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func writeInvalidPromotionRequest(w http.ResponseWriter) {
	writePromotionError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
}

func writePromotionError(w http.ResponseWriter, status int, code, message string) {
	setPromotionJSONHeaders(w)
	writePromotionJSON(w, status, promotionErrorEnvelope{Error: promotionErrorDTO{Code: code, Message: message}})
}

func writePromotionJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
