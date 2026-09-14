package companies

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

const maxCompanyCreateBody = 16 * 1024

type createMainAccountRequest struct {
	CustomerNumber *string `json:"customer_number"`
	Email          string  `json:"email"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Phone          *string `json:"phone"`
}

type createCompanyRequest struct {
	Name       string  `json:"name"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Address    string  `json:"address"`
	PostalCode string  `json:"postal_code"`
	Locality   string  `json:"locality"`
	Country    string  `json:"country"`
}

type createRequest struct {
	MainAccount *createMainAccountRequest `json:"main_account"`
	Company     *createCompanyRequest     `json:"company"`
}

type createdMainAccountDTO struct {
	ID             string  `json:"id"`
	CustomerNumber *string `json:"customer_number"`
	Email          string  `json:"email"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Phone          *string `json:"phone"`
	Active         bool    `json:"active"`
}

type createdCompanyDTO struct {
	ID                  string                `json:"id"`
	Name                string                `json:"name"`
	Email               *string               `json:"email"`
	Phone               *string               `json:"phone"`
	Address             string                `json:"address"`
	PostalCode          string                `json:"postal_code"`
	Locality            string                `json:"locality"`
	Country             string                `json:"country"`
	Active              bool                  `json:"active"`
	CreatedAt           string                `json:"created_at"`
	UpdatedAt           string                `json:"updated_at"`
	MainAccount         createdMainAccountDTO `json:"main_account"`
	PasswordSetupStatus string                `json:"password_setup_status,omitempty"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	var request createRequest
	if !decodeCompanyCreateJSON(w, r, &request) {
		return
	}
	if request.MainAccount == nil || request.Company == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Données société invalides.")
		return
	}
	if h.creator == nil || h.identityReader == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de créer la société.")
		return
	}
	actor, ok := h.identityReader(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de créer la société.")
		return
	}
	created, err := h.creator.Create(r.Context(), actor, CreateInput{
		MainAccount: CreateMainAccountInput{CustomerNumber: request.MainAccount.CustomerNumber, Email: request.MainAccount.Email,
			FirstName: request.MainAccount.FirstName, LastName: request.MainAccount.LastName, Phone: request.MainAccount.Phone},
		Company: CreateCompanyInput{Name: request.Company.Name, Email: request.Company.Email, Phone: request.Company.Phone,
			Address: request.Company.Address, PostalCode: request.Company.PostalCode, Locality: request.Company.Locality, Country: request.Company.Country},
	})
	switch {
	case errors.Is(err, ErrInvalidCompany):
		writeError(w, http.StatusBadRequest, "invalid_request", "Données société invalides.")
	case errors.Is(err, ErrCompanyCreationForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrEmailAlreadyExists):
		writeError(w, http.StatusConflict, "email_already_exists", "Cet email de connexion est déjà utilisé.")
	case errors.Is(err, ErrCustomerNumberAlreadyUsed):
		writeError(w, http.StatusConflict, "customer_number_already_exists", "Ce numéro client est déjà utilisé.")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de créer la société.")
	default:
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(struct {
			Company createdCompanyDTO `json:"company"`
		}{Company: toCreatedCompanyDTO(created)})
	}
}

func toCreatedCompanyDTO(company CreatedCompany) createdCompanyDTO {
	return createdCompanyDTO{ID: strconv.FormatInt(company.ID, 10), Name: company.Name, Email: company.Email, Phone: company.Phone,
		Address: company.Address, PostalCode: company.PostalCode, Locality: company.Locality, Country: company.Country,
		Active: company.Active, CreatedAt: company.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		UpdatedAt:           company.UpdatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		PasswordSetupStatus: company.PasswordSetupStatus,
		MainAccount: createdMainAccountDTO{ID: strconv.FormatInt(company.MainAccount.ID, 10), CustomerNumber: company.MainAccount.CustomerNumber,
			Email: company.MainAccount.Email, FirstName: company.MainAccount.FirstName, LastName: company.MainAccount.LastName,
			Phone: company.MainAccount.Phone, Active: company.MainAccount.Active}}
}

func decodeCompanyCreateJSON(w http.ResponseWriter, r *http.Request, destination *createRequest) bool {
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
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	if err := rejectDuplicateCompanyJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var extra interface{}
	if decoder.Decode(&extra) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func isCompanyJSONContentType(value string) bool {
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

func rejectDuplicateCompanyJSONFields(decoder *json.Decoder) error {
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
		seen := map[string]struct{}{}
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
			if err := rejectDuplicateCompanyJSONFields(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := rejectDuplicateCompanyJSONFields(decoder); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}
