package companies

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

type updateCompanyRequest struct {
	Name              string  `json:"name"`
	Email             *string `json:"email"`
	Phone             *string `json:"phone"`
	Address           string  `json:"address"`
	PostalCode        string  `json:"postal_code"`
	Locality          string  `json:"locality"`
	Country           string  `json:"country"`
	ExpectedUpdatedAt string  `json:"expected_updated_at"`
}

var updateCompanyFields = []string{
	"name", "email", "phone", "address", "postal_code", "locality", "country", "expected_updated_at",
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	setCompanyDetailHeaders(w)
	id, ok := parseCompanyID(r.PathValue("id"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.detailUpdater == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger la société.")
		return
	}
	company, err := h.detailUpdater.Get(r.Context(), actor, id)
	writeCompanyDetailResult(w, company, err, "Impossible de charger la société.")
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	setCompanyDetailHeaders(w)
	id, ok := parseCompanyID(r.PathValue("id"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	var request updateCompanyRequest
	if !decodeCompanyUpdateJSON(w, r, &request) {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.detailUpdater == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de mettre à jour la société.")
		return
	}
	company, err := h.detailUpdater.Update(r.Context(), actor, id, UpdateInput{
		Name: request.Name, Email: request.Email, Phone: request.Phone, Address: request.Address,
		PostalCode: request.PostalCode, Locality: request.Locality, Country: request.Country,
		ExpectedUpdatedAt: expected,
	})
	writeCompanyDetailResult(w, company, err, "Impossible de mettre à jour la société.")
}

func (h *Handler) adminActor(r *http.Request) (AdminActor, bool) {
	if h.identityReader == nil {
		return AdminActor{}, false
	}
	return h.identityReader(r.Context())
}

func writeCompanyDetailResult(w http.ResponseWriter, company CreatedCompany, err error, internalMessage string) {
	switch {
	case errors.Is(err, ErrInvalidCompany):
		writeError(w, http.StatusBadRequest, "invalid_request", "Données société invalides.")
	case errors.Is(err, ErrCompanyCreationForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrCompanyNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Société introuvable.")
	case errors.Is(err, ErrCompanyStale):
		writeError(w, http.StatusConflict, "stale_company", "La société a été modifiée entre-temps.")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", internalMessage)
	default:
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(struct {
			Company createdCompanyDTO `json:"company"`
		}{Company: toCreatedCompanyDTO(company)})
	}
}

func setCompanyDetailHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func parseCompanyID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == raw
}

func decodeCompanyUpdateJSON(w http.ResponseWriter, r *http.Request, destination *updateCompanyRequest) bool {
	values := r.Header.Values("Content-Type")
	if len(values) != 1 || !isCompanyJSONContentType(values[0]) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCompanyCreateBody+1))
	if len(payload) > maxCompanyCreateBody {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' ||
		rejectDuplicateCompanyJSONFields(json.NewDecoder(bytes.NewReader(payload))) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil || !hasExactCompanyUpdateFields(fields) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func hasExactCompanyUpdateFields(fields map[string]json.RawMessage) bool {
	if len(fields) != len(updateCompanyFields) {
		return false
	}
	for _, field := range updateCompanyFields {
		if _, exists := fields[field]; !exists {
			return false
		}
	}
	return true
}
