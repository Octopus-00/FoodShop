package schedule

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

const maxScheduleBody = 64 * 1024

type Manager interface {
	Get(context.Context) (Schedule, error)
	Update(context.Context, UpdateInput) (Schedule, error)
}

type Handler struct{ manager Manager }

func NewHandler(manager Manager) *Handler { return &Handler{manager: manager} }

type rangeDTO struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type dayDTO struct {
	DayOfWeek int16      `json:"day_of_week"`
	Ranges    []rangeDTO `json:"ranges"`
}
type inputDayDTO struct {
	DayOfWeek int16       `json:"day_of_week"`
	Ranges    *[]rangeDTO `json:"ranges"`
}
type scheduleDTO struct {
	Timezone string   `json:"timezone"`
	Version  string   `json:"version"`
	Days     []dayDTO `json:"days"`
}
type updateDTO struct {
	ExpectedVersion *string        `json:"expected_version"`
	Days            *[]inputDayDTO `json:"days"`
}

func (handler *Handler) Get(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	result, err := handler.manager.Get(r.Context())
	if err != nil {
		writeScheduleError(w, 500, "internal_error", "Impossible de charger les horaires.")
		return
	}
	writeScheduleJSON(w, 200, toScheduleDTO(result))
}

func (handler *Handler) Update(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	var request updateDTO
	if !decodeScheduleJSON(w, r, &request) {
		return
	}
	if request.ExpectedVersion == nil || request.Days == nil {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, *request.ExpectedVersion)
	if err != nil {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	days := make([]Day, len(*request.Days))
	for index, day := range *request.Days {
		if day.Ranges == nil {
			writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
			return
		}
		days[index] = Day{DayOfWeek: day.DayOfWeek, Ranges: make([]Range, len(*day.Ranges))}
		for rangeIndex, value := range *day.Ranges {
			days[index].Ranges[rangeIndex] = Range{Start: value.Start, End: value.End}
		}
	}
	result, err := handler.manager.Update(r.Context(), UpdateInput{ExpectedVersion: expected, Days: days})
	switch {
	case errors.Is(err, ErrInvalidSchedule):
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrStaleSchedule):
		writeScheduleError(w, 409, "stale_shop_schedule", "Les horaires ont été modifiés entre-temps.")
	case err != nil:
		writeScheduleError(w, 500, "internal_error", "Impossible d'enregistrer les horaires.")
	default:
		writeScheduleJSON(w, 200, toScheduleDTO(result))
	}
}

func toScheduleDTO(value Schedule) scheduleDTO {
	days := make([]dayDTO, len(value.Days))
	for index, day := range value.Days {
		days[index] = dayDTO{DayOfWeek: day.DayOfWeek, Ranges: make([]rangeDTO, len(day.Ranges))}
		for rangeIndex, current := range day.Ranges {
			days[index].Ranges[rangeIndex] = rangeDTO{Start: current.Start, End: current.End}
		}
	}
	return scheduleDTO{Timezone: value.Timezone, Version: value.Version.UTC().Format(time.RFC3339Nano), Days: days}
}

func decodeScheduleJSON(w http.ResponseWriter, r *http.Request, destination *updateDTO) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeScheduleError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxScheduleBody+1))
	if len(payload) > maxScheduleBody {
		writeScheduleError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	if err != nil || !utf8.Valid(payload) || hasDuplicateScheduleKeys(payload) {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	var extra json.RawMessage
	if decoder.Decode(&extra) != io.EOF {
		writeScheduleError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func hasDuplicateScheduleKeys(payload []byte) bool {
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

func writeScheduleError(w http.ResponseWriter, status int, code, message string) {
	writeScheduleJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func writeScheduleJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
