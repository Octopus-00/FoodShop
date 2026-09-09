package companies

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"unicode/utf8"
)

type companyActivationRequest struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

func (h *Handler) Deactivate(w http.ResponseWriter, r *http.Request) { h.changeActive(w, r, false) }
func (h *Handler) Activate(w http.ResponseWriter, r *http.Request)   { h.changeActive(w, r, true) }

func (h *Handler) changeActive(w http.ResponseWriter, r *http.Request, active bool) {
	setCompanyDetailHeaders(w)
	id, ok := parseCompanyID(r.PathValue("id"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	request, ok := decodeCompanyActivationJSON(w, r)
	if !ok {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.activation == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de modifier l'état de la société.")
		return
	}
	if active {
		err = h.activation.Activate(r.Context(), actor, id, expected)
	} else {
		err = h.activation.Deactivate(r.Context(), actor, id, expected)
	}
	if writeCompanyActivationError(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeCompanyActivationError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrInvalidCompany):
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrCompanyCreationForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrCompanyNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Société introuvable.")
	case errors.Is(err, ErrCompanyStale):
		writeError(w, http.StatusConflict, "stale_company", "La société a été modifiée entre-temps.")
	case errors.Is(err, ErrCompanyAlreadyActive):
		writeError(w, http.StatusConflict, "already_active", "La société est déjà active.")
	case errors.Is(err, ErrCompanyAlreadyInactive):
		writeError(w, http.StatusConflict, "already_inactive", "La société est déjà inactive.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de modifier l'état de la société.")
	}
	return true
}

func decodeCompanyActivationJSON(w http.ResponseWriter, r *http.Request) (companyActivationRequest, bool) {
	var result companyActivationRequest
	values := r.Header.Values("Content-Type")
	if len(values) != 1 || !isCompanyJSONContentType(values[0]) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return result, false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCompanyCreateBody+1))
	if len(payload) > maxCompanyCreateBody {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return result, false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' ||
		rejectDuplicateCompanyJSONFields(json.NewDecoder(bytes.NewReader(payload))) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil || len(fields) != 1 || fields["expected_updated_at"] == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&result) != nil || result.ExpectedUpdatedAt == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	return result, true
}
