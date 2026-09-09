package shopexceptions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

const maxBody = 16 * 1024

type Manager interface {
	List(context.Context) ([]Exception, error)
	Create(context.Context, CreateInput) (Exception, error)
	Update(context.Context, UpdateInput) (Exception, error)
	Delete(context.Context, DeleteInput) error
}

type Handler struct{ manager Manager }

func NewHandler(manager Manager) *Handler { return &Handler{manager: manager} }

type rangeDTO struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type exceptionDTO struct {
	ID            string     `json:"id"`
	ExceptionDate string     `json:"exception_date"`
	Reason        *string    `json:"reason"`
	Ranges        []rangeDTO `json:"ranges"`
	CreatedAt     string     `json:"created_at"`
	UpdatedAt     string     `json:"updated_at"`
}
type listDTO struct {
	Items []exceptionDTO `json:"items"`
}
type createDTO struct {
	ExceptionDate *string     `json:"exception_date"`
	Reason        *string     `json:"reason"`
	Ranges        *[]rangeDTO `json:"ranges"`
}
type updateDTO struct {
	ExceptionDate     *string     `json:"exception_date"`
	Reason            *string     `json:"reason"`
	Ranges            *[]rangeDTO `json:"ranges"`
	ExpectedUpdatedAt *string     `json:"expected_updated_at"`
}
type deleteDTO struct {
	ExpectedUpdatedAt *string `json:"expected_updated_at"`
}

func (handler *Handler) List(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	items, err := handler.manager.List(r.Context())
	if err != nil {
		writeError(w, 500, "internal_error", "Impossible de charger les exceptions d'ouverture.")
		return
	}
	dtos := make([]exceptionDTO, len(items))
	for index, item := range items {
		dtos[index] = toDTO(item)
	}
	writeJSON(w, 200, listDTO{Items: dtos})
}

func (handler *Handler) Create(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	var request createDTO
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExceptionDate == nil || request.Ranges == nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	result, err := handler.manager.Create(r.Context(), CreateInput{ExceptionDate: *request.ExceptionDate, Reason: request.Reason, Ranges: fromDTO(*request.Ranges)})
	writeMutation(w, result, err, 201)
}

func (handler *Handler) Update(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	id, ok := canonicalID(r.PathValue("id"))
	if !ok {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	var request updateDTO
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExceptionDate == nil || request.Ranges == nil || request.ExpectedUpdatedAt == nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, *request.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	result, err := handler.manager.Update(r.Context(), UpdateInput{ID: id, ExceptionDate: *request.ExceptionDate, Reason: request.Reason, Ranges: fromDTO(*request.Ranges), ExpectedUpdatedAt: expected})
	writeMutation(w, result, err, 200)
}

func (handler *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	id, ok := canonicalID(r.PathValue("id"))
	if !ok {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	var request deleteDTO
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExpectedUpdatedAt == nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, *request.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	err = handler.manager.Delete(r.Context(), DeleteInput{ID: id, ExpectedUpdatedAt: expected})
	switch {
	case errors.Is(err, ErrInvalidInput):
		writeError(w, 400, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrStale):
		writeError(w, 409, "stale_company_shop_exception", "L'exception a été modifiée entre-temps.")
	case errors.Is(err, ErrNotFound):
		writeError(w, 404, "not_found", "Ressource introuvable.")
	case err != nil:
		writeError(w, 500, "internal_error", "Impossible de supprimer l'exception d'ouverture.")
	default:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(204)
	}
}

func writeMutation(w http.ResponseWriter, value Exception, err error, status int) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		writeError(w, 400, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrDateExists):
		writeError(w, 409, "company_shop_exception_date_exists", "Une exception existe déjà pour cette date.")
	case errors.Is(err, ErrStale):
		writeError(w, 409, "stale_company_shop_exception", "L'exception a été modifiée entre-temps.")
	case errors.Is(err, ErrNotFound):
		writeError(w, 404, "not_found", "Ressource introuvable.")
	case err != nil:
		writeError(w, 500, "internal_error", "Impossible d'enregistrer l'exception d'ouverture.")
	default:
		writeJSON(w, status, toDTO(value))
	}
}

func toDTO(value Exception) exceptionDTO {
	ranges := make([]rangeDTO, len(value.Ranges))
	for index, current := range value.Ranges {
		ranges[index] = rangeDTO{Start: current.Start, End: current.End}
	}
	return exceptionDTO{ID: strconv.FormatInt(value.ID, 10), ExceptionDate: value.ExceptionDate.Format("2006-01-02"), Reason: value.Reason, Ranges: ranges, CreatedAt: value.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: value.UpdatedAt.UTC().Format(time.RFC3339Nano)}
}

func fromDTO(values []rangeDTO) []Range {
	result := make([]Range, len(values))
	for index, value := range values {
		result[index] = Range{Start: value.Start, End: value.End}
	}
	return result
}

func canonicalID(value string) (int64, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if len(payload) > maxBody {
		writeError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	if err != nil || !utf8.Valid(payload) || hasDuplicateKeys(payload) {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	var extra json.RawMessage
	if decoder.Decode(&extra) != io.EOF {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func hasDuplicateKeys(payload []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	var walk func() error
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]struct{}{}
			for decoder.More() {
				keyToken, tokenErr := decoder.Token()
				if tokenErr != nil {
					return tokenErr
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("invalid key")
				}
				if _, exists := seen[key]; exists {
					return errors.New("duplicate key")
				}
				seen[key] = struct{}{}
				if err = walk(); err != nil {
					return err
				}
			}
			_, err = decoder.Token()
			return err
		case '[':
			for decoder.More() {
				if err = walk(); err != nil {
					return err
				}
			}
			_, err = decoder.Token()
			return err
		default:
			return errors.New("invalid delimiter")
		}
	}
	return walk() != nil
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
