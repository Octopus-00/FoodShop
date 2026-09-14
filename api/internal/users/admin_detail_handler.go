package users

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

type adminUpdateUserRequest struct {
	CustomerNumber    *string `json:"customer_number"`
	Email             string  `json:"email"`
	FirstName         string  `json:"first_name"`
	LastName          string  `json:"last_name"`
	Phone             *string `json:"phone"`
	Address           *string `json:"address"`
	PostalCode        *string `json:"postal_code"`
	Locality          *string `json:"locality"`
	Country           *string `json:"country"`
	ExpectedUpdatedAt string  `json:"expected_updated_at"`
}

var adminUpdateUserFields = []string{
	"customer_number", "email", "first_name", "last_name", "phone",
	"address", "postal_code", "locality", "country", "expected_updated_at",
}

func (h *AdminHandler) Get(w http.ResponseWriter, r *http.Request) {
	setAdminUserDetailHeaders(w)
	id, ok := parseAdminUserID(r.PathValue("id"))
	if !ok || r.URL.RawQuery != "" {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.detailUpdater == nil {
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger l'utilisateur.")
		return
	}
	user, err := h.detailUpdater.Get(r.Context(), actor, id)
	writeAdminUserDetailResult(w, user, err, "Impossible de charger l'utilisateur.")
}

func (h *AdminHandler) Update(w http.ResponseWriter, r *http.Request) {
	setAdminUserDetailHeaders(w)
	id, ok := parseAdminUserID(r.PathValue("id"))
	if !ok || r.URL.RawQuery != "" {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	var request adminUpdateUserRequest
	if !decodeAdminUserUpdateJSON(w, r, &request) {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.detailUpdater == nil {
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de mettre à jour l'utilisateur.")
		return
	}
	user, err := h.detailUpdater.Update(r.Context(), actor, id, AdminUpdateInput{
		CustomerNumber: request.CustomerNumber, Email: request.Email,
		FirstName: request.FirstName, LastName: request.LastName, Phone: request.Phone,
		Address: request.Address, PostalCode: request.PostalCode, Locality: request.Locality,
		Country: request.Country, ExpectedUpdatedAt: expected,
	})
	writeAdminUserDetailResult(w, user, err, "Impossible de mettre à jour l'utilisateur.")
}

func (h *AdminHandler) adminActor(r *http.Request) (AdminCreateActor, bool) {
	if h.identityReader == nil {
		return AdminCreateActor{}, false
	}
	return h.identityReader(r.Context())
}

func writeAdminUserDetailResult(w http.ResponseWriter, user AdminCreatedUser, err error, internalMessage string) {
	switch {
	case errors.Is(err, ErrInvalidAdminUser):
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Données utilisateur invalides.")
	case errors.Is(err, ErrAdminUserForbidden):
		writeAdminUsersError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrAdminUserNotFound):
		writeAdminUsersError(w, http.StatusNotFound, "not_found", "Utilisateur introuvable.")
	case errors.Is(err, ErrAdminUserStale):
		writeAdminUsersError(w, http.StatusConflict, "stale_user", "L'utilisateur a été modifié entre-temps.")
	case errors.Is(err, ErrEmailAlreadyExists):
		writeAdminUsersError(w, http.StatusConflict, "email_already_exists", "Cet email est déjà utilisé.")
	case errors.Is(err, ErrCustomerNumberAlreadyExists):
		writeAdminUsersError(w, http.StatusConflict, "customer_number_already_exists", "Ce numéro client est déjà utilisé.")
	case err != nil:
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", internalMessage)
	default:
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(struct {
			User adminUserDetailDTO `json:"user"`
		}{User: toAdminUserDetailDTO(user)})
	}
}

type adminUserDetailDTO struct {
	ID               string  `json:"id"`
	CustomerNumber   *string `json:"customer_number"`
	Email            string  `json:"email"`
	FirstName        string  `json:"first_name"`
	LastName         string  `json:"last_name"`
	Phone            *string `json:"phone"`
	CustomerType     string  `json:"customer_type"`
	Role             string  `json:"role"`
	Address          *string `json:"address"`
	PostalCode       *string `json:"postal_code"`
	Locality         *string `json:"locality"`
	Country          *string `json:"country"`
	Active           bool    `json:"active"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
	PasswordSet      bool    `json:"password_set"`
	InvitationStatus string  `json:"invitation_status"`
}

func toAdminUserDetailDTO(user AdminCreatedUser) adminUserDetailDTO {
	return adminUserDetailDTO{
		ID: strconv.FormatInt(user.ID, 10), CustomerNumber: user.CustomerNumber,
		Email: user.Email, FirstName: user.FirstName, LastName: user.LastName, Phone: user.Phone,
		CustomerType: user.CustomerType, Role: user.Role, Address: user.Address,
		PostalCode: user.PostalCode, Locality: user.Locality, Country: user.Country, Active: user.Active,
		CreatedAt: user.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: user.UpdatedAt.UTC().Format(time.RFC3339Nano),
		PasswordSet: user.PasswordSet, InvitationStatus: user.InvitationStatus,
	}
}

func setAdminUserDetailHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func parseAdminUserID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == raw
}

func decodeAdminUserUpdateJSON(w http.ResponseWriter, r *http.Request, destination *adminUpdateUserRequest) bool {
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isAdminUserJSONContentType(contentTypes[0]) {
		writeAdminUsersError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxAdminUserCreateBody+1))
	if len(payload) > maxAdminUserCreateBody {
		writeAdminUsersError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' ||
		rejectDuplicateAdminUserJSONFields(json.NewDecoder(bytes.NewReader(payload))) != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil || !hasExactAdminUpdateFields(fields) {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func hasExactAdminUpdateFields(fields map[string]json.RawMessage) bool {
	if len(fields) != len(adminUpdateUserFields) {
		return false
	}
	for _, field := range adminUpdateUserFields {
		if _, exists := fields[field]; !exists {
			return false
		}
	}
	return true
}
