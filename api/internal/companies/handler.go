package companies

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

type Reader interface {
	List(context.Context, ListInput) (ListResult, error)
}
type Creator interface {
	Create(context.Context, AdminActor, CreateInput) (CreatedCompany, error)
}
type DetailUpdater interface {
	Get(context.Context, AdminActor, int64) (CreatedCompany, error)
	Update(context.Context, AdminActor, int64, UpdateInput) (CreatedCompany, error)
}
type ActivationManager interface {
	Deactivate(context.Context, AdminActor, int64, time.Time) error
	Activate(context.Context, AdminActor, int64, time.Time) error
}
type EmployeeAssociationManager interface {
	List(context.Context, AdminActor, int64) ([]EmployeeAssociation, error)
	Associate(context.Context, AdminActor, int64, int64) (EmployeeAssociation, error)
	Deactivate(context.Context, AdminActor, int64, int64, time.Time) error
	Activate(context.Context, AdminActor, int64, int64, time.Time) error
}
type IdentityReader func(context.Context) (AdminActor, bool)
type Handler struct {
	reader         Reader
	creator        Creator
	detailUpdater  DetailUpdater
	activation     ActivationManager
	employees      EmployeeAssociationManager
	identityReader IdentityReader
}

func (h *Handler) WithEmployees(employees EmployeeAssociationManager) *Handler {
	h.employees = employees
	return h
}

func (h *Handler) WithActivation(activation ActivationManager) *Handler {
	h.activation = activation
	return h
}

func (h *Handler) WithDetailUpdate(detailUpdater DetailUpdater, identityReader IdentityReader) *Handler {
	h.detailUpdater = detailUpdater
	h.identityReader = identityReader
	return h
}

func NewHandler(reader Reader) *Handler { return &Handler{reader: reader} }

func (h *Handler) WithCreate(creator Creator, identityReader IdentityReader) *Handler {
	h.creator = creator
	h.identityReader = identityReader
	return h
}

type mainAccountDTO struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Active    bool   `json:"active"`
}
type companyDTO struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	MainAccount   mainAccountDTO `json:"main_account"`
	EmployeeCount string         `json:"employee_count"`
	Address       string         `json:"address"`
	PostalCode    string         `json:"postal_code"`
	Locality      string         `json:"locality"`
	Country       string         `json:"country"`
	Phone         *string        `json:"phone"`
	Email         *string        `json:"email"`
	Active        bool           `json:"active"`
	CreatedAt     string         `json:"created_at"`
	UpdatedAt     string         `json:"updated_at"`
}
type pageDTO struct {
	Items []companyDTO `json:"items"`
	Page  int          `json:"page"`
	Limit int          `json:"limit"`
	Total string       `json:"total"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	input, ok := parseQuery(r)
	if !ok {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	result, err := h.reader.List(r.Context(), input)
	if err != nil {
		writeError(w, 500, "internal_error", "Impossible de charger les sociétés.")
		return
	}
	items := make([]companyDTO, len(result.Items))
	for i, x := range result.Items {
		items[i] = toDTO(x)
	}
	w.WriteHeader(200)
	_ = json.NewEncoder(w).Encode(pageDTO{Items: items, Page: input.Page, Limit: input.Limit, Total: strconv.FormatInt(result.Total, 10)})
}
func parseQuery(r *http.Request) (ListInput, bool) {
	q := r.URL.Query()
	for k, v := range q {
		if (k != "page" && k != "limit" && k != "q" && k != "active") || len(v) != 1 {
			return ListInput{}, false
		}
	}
	x := ListInput{Page: 1, Limit: 40, Search: q.Get("q")}
	if len([]rune(x.Search)) > 100 {
		return x, false
	}
	var ok bool
	if v := q.Get("page"); v != "" {
		x.Page, ok = parsePositiveInt(v, 1<<30)
		if !ok {
			return x, false
		}
	}
	if v := q.Get("limit"); v != "" {
		x.Limit, ok = parsePositiveInt(v, 100)
		if !ok {
			return x, false
		}
	}
	if v := q.Get("active"); v != "" {
		if v != "true" && v != "false" {
			return x, false
		}
		b := v == "true"
		x.Active = &b
	}
	return x, true
}
func parsePositiveInt(raw string, max int) (int, bool) {
	n, e := strconv.Atoi(raw)
	return n, e == nil && n > 0 && n <= max && raw == strconv.Itoa(n)
}
func toDTO(x Company) companyDTO {
	return companyDTO{ID: strconv.FormatInt(x.ID, 10), Name: x.Name, MainAccount: mainAccountDTO{ID: strconv.FormatInt(x.MainAccount.ID, 10), Email: x.MainAccount.Email, FirstName: x.MainAccount.FirstName, LastName: x.MainAccount.LastName, Active: x.MainAccount.Active}, EmployeeCount: strconv.FormatInt(x.EmployeeCount, 10), Address: x.Address, PostalCode: x.PostalCode, Locality: x.Locality, Country: x.Country, Phone: x.Phone, Email: x.Email, Active: x.Active, CreatedAt: x.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"), UpdatedAt: x.UpdatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")}
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
