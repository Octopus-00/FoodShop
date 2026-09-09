package deliverydays

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"
	"unicode/utf8"
)

const maxDeliveryDaysBody = 16 * 1024

type Manager interface {
	Get(context.Context) (Configuration, error)
	Update(context.Context, UpdateInput) (Configuration, error)
}

type Handler struct{ manager Manager }

func NewHandler(manager Manager) *Handler { return &Handler{manager: manager} }

type dayDTO struct {
	DayOfWeek int16 `json:"day_of_week"`
	Active    bool  `json:"active"`
}
type inputDayDTO struct {
	DayOfWeek *int16 `json:"day_of_week"`
	Active    *bool  `json:"active"`
}
type configurationDTO struct {
	Version string   `json:"version"`
	Days    []dayDTO `json:"days"`
}
type updateDTO struct {
	ExpectedVersion *string        `json:"expected_version"`
	Days            *[]inputDayDTO `json:"days"`
}

func (handler *Handler) Get(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	result, err := handler.manager.Get(r.Context())
	if err != nil {
		writeError(w, 500, "internal_error", "Impossible de charger les jours de livraison.")
		return
	}
	writeJSON(w, 200, toDTO(result))
}

func (handler *Handler) Update(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	var request updateDTO
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExpectedVersion == nil || request.Days == nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, *request.ExpectedVersion)
	if err != nil {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	days := make([]Day, len(*request.Days))
	for index, value := range *request.Days {
		if value.DayOfWeek == nil || value.Active == nil {
			writeError(w, 400, "invalid_request", "Requête invalide.")
			return
		}
		days[index] = Day{DayOfWeek: *value.DayOfWeek, Active: *value.Active}
	}
	result, err := handler.manager.Update(r.Context(), UpdateInput{ExpectedVersion: expected, Days: days})
	switch {
	case errors.Is(err, ErrInvalidDeliveryDays):
		writeError(w, 400, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrStaleDeliveryDays):
		writeError(w, 409, "stale_delivery_days", "Les jours de livraison ont été modifiés entre-temps.")
	case err != nil:
		writeError(w, 500, "internal_error", "Impossible d'enregistrer les jours de livraison.")
	default:
		writeJSON(w, 200, toDTO(result))
	}
}

func toDTO(value Configuration) configurationDTO {
	days := make([]dayDTO, len(value.Days))
	for index, day := range value.Days {
		days[index] = dayDTO{DayOfWeek: day.DayOfWeek, Active: day.Active}
	}
	return configurationDTO{Version: value.Version.UTC().Format(time.RFC3339Nano), Days: days}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination *updateDTO) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxDeliveryDaysBody+1))
	if len(payload) > maxDeliveryDaysBody {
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
				keyToken, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("invalid object key")
				}
				if _, exists := seen[key]; exists {
					return errors.New("duplicate object key")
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
			return errors.New("unexpected delimiter")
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
