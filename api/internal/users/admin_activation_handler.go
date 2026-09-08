package users

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"unicode/utf8"
)

type adminActivationRequest struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

func (h *AdminHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	h.changeActive(w, r, false)
}
func (h *AdminHandler) Activate(w http.ResponseWriter, r *http.Request) { h.changeActive(w, r, true) }

func (h *AdminHandler) changeActive(w http.ResponseWriter, r *http.Request, active bool) {
	setAdminUserDetailHeaders(w)
	id, ok := parseAdminUserID(r.PathValue("id"))
	if !ok || r.URL.RawQuery != "" {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	request, ok := decodeAdminActivationJSON(w, r)
	if !ok {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.activation == nil {
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de modifier l'état de l'utilisateur.")
		return
	}
	if active {
		err = h.activation.Activate(r.Context(), actor, id, expected)
	} else {
		err = h.activation.Deactivate(r.Context(), actor, id, expected)
	}
	if writeAdminActivationError(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeAdminActivationError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrInvalidAdminUser):
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrAdminUserForbidden):
		writeAdminUsersError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrAdminUserNotFound):
		writeAdminUsersError(w, http.StatusNotFound, "not_found", "Utilisateur introuvable.")
	case errors.Is(err, ErrAdminUserStale):
		writeAdminUsersError(w, http.StatusConflict, "stale_user", "L'utilisateur a été modifié entre-temps.")
	case errors.Is(err, ErrAdminUserAlreadyActive):
		writeAdminUsersError(w, http.StatusConflict, "already_active", "L'utilisateur est déjà actif.")
	case errors.Is(err, ErrAdminUserAlreadyInactive):
		writeAdminUsersError(w, http.StatusConflict, "already_inactive", "L'utilisateur est déjà inactif.")
	case errors.Is(err, ErrCannotDeactivateSelf):
		writeAdminUsersError(w, http.StatusConflict, "cannot_deactivate_self", "Vous ne pouvez pas désactiver votre propre compte.")
	case errors.Is(err, ErrLastActiveAdmin):
		writeAdminUsersError(w, http.StatusConflict, "last_active_admin", "Le dernier administrateur actif ne peut pas être désactivé.")
	default:
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de modifier l'état de l'utilisateur.")
	}
	return true
}

func decodeAdminActivationJSON(w http.ResponseWriter, r *http.Request) (adminActivationRequest, bool) {
	var result adminActivationRequest
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isAdminUserJSONContentType(contentTypes[0]) {
		writeAdminUsersError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return result, false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxAdminUserCreateBody+1))
	if len(payload) > maxAdminUserCreateBody {
		writeAdminUsersError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return result, false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' ||
		rejectDuplicateAdminUserJSONFields(json.NewDecoder(bytes.NewReader(payload))) != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil || len(fields) != 1 || fields["expected_updated_at"] == nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&result) != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	return result, true
}
