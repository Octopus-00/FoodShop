package companies

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

type EmployeeCompaniesLister interface {
	List(context.Context, EmployeeShopIdentity) ([]EmployeeCompany, error)
}

type EmployeeShopIdentityReader func(context.Context) (EmployeeShopIdentity, bool)

// EmployeeCompaniesHandler est une frontière self-service distincte du
// Handler Admin. Il ne reçoit jamais d'identifiant Employee depuis le client.
type EmployeeCompaniesHandler struct {
	lister         EmployeeCompaniesLister
	identityReader EmployeeShopIdentityReader
}

func NewEmployeeCompaniesHandler(
	lister EmployeeCompaniesLister,
	identityReader EmployeeShopIdentityReader,
) *EmployeeCompaniesHandler {
	return &EmployeeCompaniesHandler{lister: lister, identityReader: identityReader}
}

type employeeCompanyDTO struct {
	CompanyID string `json:"company_id"`
	Name      string `json:"name"`
}

func (handler *EmployeeCompaniesHandler) List(w http.ResponseWriter, r *http.Request) {
	setCompanyDetailHeaders(w)
	if r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.identityReader == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger les sociétés accessibles.")
		return
	}
	identity, ok := handler.identityReader(r.Context())
	if !ok || handler.lister == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger les sociétés accessibles.")
		return
	}
	items, err := handler.lister.List(r.Context(), identity)
	if errors.Is(err, ErrEmployeeCompaniesForbidden) {
		writeError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger les sociétés accessibles.")
		return
	}
	result := make([]employeeCompanyDTO, len(items))
	for index, item := range items {
		result[index] = employeeCompanyDTO{CompanyID: strconv.FormatInt(item.CompanyID, 10), Name: item.Name}
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(struct {
		Items []employeeCompanyDTO `json:"items"`
	}{Items: result})
}
