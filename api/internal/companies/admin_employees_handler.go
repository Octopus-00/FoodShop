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

type associateEmployeeRequest struct {
	EmployeeUserID string `json:"employee_user_id"`
}

type employeePermissionTransitionRequest struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

type associatedEmployeeDTO struct {
	ID        string `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Active    bool   `json:"active"`
}

type employeeAssociationDTO struct {
	Employee  associatedEmployeeDTO `json:"employee"`
	Active    bool                  `json:"active"`
	CreatedAt string                `json:"created_at"`
	UpdatedAt string                `json:"updated_at"`
}

func (h *Handler) ListEmployees(w http.ResponseWriter, r *http.Request) {
	setCompanyDetailHeaders(w)
	companyID, ok := parseCompanyID(r.PathValue("companyId"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.employees == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger les employés associés.")
		return
	}
	items, err := h.employees.List(r.Context(), actor, companyID)
	if writeEmployeeAssociationError(w, err, "Impossible de charger les employés associés.") {
		return
	}
	dtos := make([]employeeAssociationDTO, len(items))
	for i, item := range items {
		dtos[i] = toEmployeeAssociationDTO(item)
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(struct {
		Items []employeeAssociationDTO `json:"items"`
	}{Items: dtos})
}

func (h *Handler) AssociateEmployee(w http.ResponseWriter, r *http.Request) {
	setCompanyDetailHeaders(w)
	companyID, ok := parseCompanyID(r.PathValue("companyId"))
	if !ok || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	request, ok := decodeAssociateEmployeeJSON(w, r)
	if !ok {
		return
	}
	employeeID, ok := parseCompanyID(request.EmployeeUserID)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.employees == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible d'associer cet employé.")
		return
	}
	association, err := h.employees.Associate(r.Context(), actor, companyID, employeeID)
	if writeEmployeeAssociationError(w, err, "Impossible d'associer cet employé.") {
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(toEmployeeAssociationDTO(association))
}

func (h *Handler) DeactivateEmployee(w http.ResponseWriter, r *http.Request) {
	h.changeEmployeePermission(w, r, false)
}

func (h *Handler) ActivateEmployee(w http.ResponseWriter, r *http.Request) {
	h.changeEmployeePermission(w, r, true)
}

func (h *Handler) changeEmployeePermission(w http.ResponseWriter, r *http.Request, active bool) {
	setCompanyDetailHeaders(w)
	companyID, companyOK := parseCompanyID(r.PathValue("companyId"))
	employeeID, employeeOK := parseCompanyID(r.PathValue("employeeUserId"))
	if !companyOK || !employeeOK || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	request, ok := decodeEmployeePermissionTransitionJSON(w, r)
	if !ok {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.adminActor(r)
	if !ok || h.employees == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de modifier cette association.")
		return
	}
	if active {
		err = h.employees.Activate(r.Context(), actor, companyID, employeeID, expected)
	} else {
		err = h.employees.Deactivate(r.Context(), actor, companyID, employeeID, expected)
	}
	if writeEmployeePermissionTransitionError(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func toEmployeeAssociationDTO(item EmployeeAssociation) employeeAssociationDTO {
	return employeeAssociationDTO{
		Employee: associatedEmployeeDTO{ID: strconv.FormatInt(item.Employee.ID, 10), FirstName: item.Employee.FirstName, LastName: item.Employee.LastName, Email: item.Employee.Email, Active: item.Employee.Active},
		Active:   item.Active, CreatedAt: item.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"), UpdatedAt: item.UpdatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
	}
}

func writeEmployeeAssociationError(w http.ResponseWriter, err error, internalMessage string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrEmployeeAssociationInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrEmployeeAssociationForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrCompanyNotFound), errors.Is(err, ErrEmployeeNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrAssociationAlreadyExists):
		writeError(w, http.StatusConflict, "association_already_exists", "Cet employé est déjà associé à cette société.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", internalMessage)
	}
	return true
}

func writeEmployeePermissionTransitionError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrEmployeeAssociationInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrEmployeeAssociationForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrEmployeeAssociationNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Association introuvable.")
	case errors.Is(err, ErrEmployeePermissionStale):
		writeError(w, http.StatusConflict, "stale_employee_permission", "Cette association a été modifiée entre-temps.")
	case errors.Is(err, ErrEmployeePermissionActive):
		writeError(w, http.StatusConflict, "already_active", "Cette association est déjà active.")
	case errors.Is(err, ErrEmployeePermissionInactive):
		writeError(w, http.StatusConflict, "already_inactive", "Cette association est déjà inactive.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de modifier cette association.")
	}
	return true
}

func decodeAssociateEmployeeJSON(w http.ResponseWriter, r *http.Request) (associateEmployeeRequest, bool) {
	var result associateEmployeeRequest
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
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' || rejectDuplicateCompanyJSONFields(json.NewDecoder(bytes.NewReader(payload))) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil || len(fields) != 1 || fields["employee_user_id"] == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&result) != nil || result.EmployeeUserID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return result, false
	}
	return result, true
}

func decodeEmployeePermissionTransitionJSON(w http.ResponseWriter, r *http.Request) (employeePermissionTransitionRequest, bool) {
	var result employeePermissionTransitionRequest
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
