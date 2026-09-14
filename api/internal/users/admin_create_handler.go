package users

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
)

const maxAdminUserCreateBody = 16 * 1024

type adminCreateUserRequest struct {
	Role           string  `json:"role"`
	CustomerType   string  `json:"customer_type"`
	CustomerNumber *string `json:"customer_number"`
	Email          string  `json:"email"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Phone          *string `json:"phone"`
	Address        *string `json:"address"`
	PostalCode     *string `json:"postal_code"`
	Locality       *string `json:"locality"`
	Country        *string `json:"country"`
}

type adminCreatedUserDTO struct {
	ID                  string  `json:"id"`
	CustomerNumber      *string `json:"customer_number"`
	Email               string  `json:"email"`
	FirstName           string  `json:"first_name"`
	LastName            string  `json:"last_name"`
	Phone               *string `json:"phone"`
	CustomerType        string  `json:"customer_type"`
	Role                string  `json:"role"`
	Address             *string `json:"address"`
	PostalCode          *string `json:"postal_code"`
	Locality            *string `json:"locality"`
	Country             *string `json:"country"`
	Active              bool    `json:"active"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
	PasswordSetupStatus string  `json:"password_setup_status,omitempty"`
}

func (h *AdminHandler) Create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	var request adminCreateUserRequest
	if !decodeAdminUserCreateJSON(w, r, &request) {
		return
	}
	if h.creator == nil || h.identityReader == nil {
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de créer l'utilisateur.")
		return
	}
	actor, ok := h.identityReader(r.Context())
	if !ok {
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de créer l'utilisateur.")
		return
	}
	created, err := h.creator.Create(r.Context(), actor, AdminCreateInput{
		Role: request.Role, CustomerType: request.CustomerType, CustomerNumber: request.CustomerNumber,
		Email: request.Email, FirstName: request.FirstName,
		LastName: request.LastName, Phone: request.Phone, Address: request.Address,
		PostalCode: request.PostalCode, Locality: request.Locality, Country: request.Country,
	})
	switch {
	case errors.Is(err, ErrInvalidAdminUser):
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Données utilisateur invalides.")
		return
	case errors.Is(err, ErrAdminUserForbidden):
		writeAdminUsersError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
		return
	case errors.Is(err, ErrEmailAlreadyExists):
		writeAdminUsersError(w, http.StatusConflict, "email_already_exists", "Cet email est déjà utilisé.")
		return
	case errors.Is(err, ErrCustomerNumberAlreadyExists):
		writeAdminUsersError(w, http.StatusConflict, "customer_number_already_exists", "Ce numéro client est déjà utilisé.")
		return
	case err != nil:
		writeAdminUsersError(w, http.StatusInternalServerError, "internal_error", "Impossible de créer l'utilisateur.")
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(struct {
		User adminCreatedUserDTO `json:"user"`
	}{User: toAdminCreatedUserDTO(created)})
}

func toAdminCreatedUserDTO(user AdminCreatedUser) adminCreatedUserDTO {
	return adminCreatedUserDTO{
		ID: strconv.FormatInt(user.ID, 10), CustomerNumber: user.CustomerNumber,
		Email: user.Email, FirstName: user.FirstName, LastName: user.LastName,
		Phone: user.Phone, CustomerType: user.CustomerType, Role: user.Role,
		Address: user.Address, PostalCode: user.PostalCode, Locality: user.Locality,
		Country: user.Country, Active: user.Active,
		CreatedAt:           user.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		UpdatedAt:           user.UpdatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		PasswordSetupStatus: user.PasswordSetupStatus,
	}
}

func decodeAdminUserCreateJSON(w http.ResponseWriter, r *http.Request, destination *adminCreateUserRequest) bool {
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
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	if err := rejectDuplicateAdminUserJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		writeAdminUsersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func isAdminUserJSONContentType(value string) bool {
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

func rejectDuplicateAdminUserJSONFields(decoder *json.Decoder) error {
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
				return errors.New("invalid JSON object key")
			}
			if _, exists := seen[key]; exists {
				return errors.New("duplicate JSON field")
			}
			seen[key] = struct{}{}
			if err := rejectDuplicateAdminUserJSONFields(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := rejectDuplicateAdminUserJSONFields(decoder); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}
