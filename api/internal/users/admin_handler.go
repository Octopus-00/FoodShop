package users

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type AdminReader interface {
	ListAdmin(context.Context, AdminListInput) (AdminListResult, error)
}
type AdminCreator interface {
	Create(context.Context, AdminCreateActor, AdminCreateInput) (AdminCreatedUser, error)
}
type AdminDetailUpdater interface {
	Get(context.Context, AdminCreateActor, int64) (AdminCreatedUser, error)
	Update(context.Context, AdminCreateActor, int64, AdminUpdateInput) (AdminCreatedUser, error)
}
type AdminActivationManager interface {
	Deactivate(context.Context, AdminCreateActor, int64, time.Time) error
	Activate(context.Context, AdminCreateActor, int64, time.Time) error
}
type AdminIdentityReader func(context.Context) (AdminCreateActor, bool)
type AdminHandler struct {
	reader         AdminReader
	creator        AdminCreator
	detailUpdater  AdminDetailUpdater
	activation     AdminActivationManager
	identityReader AdminIdentityReader
}

func (h *AdminHandler) WithActivation(service AdminActivationManager) *AdminHandler {
	h.activation = service
	return h
}

func NewAdminHandler(reader AdminReader) *AdminHandler { return &AdminHandler{reader: reader} }

func (h *AdminHandler) WithCreate(creator AdminCreator, identityReader AdminIdentityReader) *AdminHandler {
	h.creator = creator
	h.identityReader = identityReader
	return h
}

func (h *AdminHandler) WithDetailUpdate(service AdminDetailUpdater, identityReader AdminIdentityReader) *AdminHandler {
	h.detailUpdater = service
	h.identityReader = identityReader
	return h
}

type adminCompanyDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type adminUserDTO struct {
	ID           string           `json:"id"`
	Email        string           `json:"email"`
	FirstName    string           `json:"first_name"`
	LastName     string           `json:"last_name"`
	Role         string           `json:"role"`
	CustomerType string           `json:"customer_type"`
	Active       bool             `json:"active"`
	Company      *adminCompanyDTO `json:"company"`
	CreatedAt    string           `json:"created_at"`
	UpdatedAt    string           `json:"updated_at"`
}
type adminUsersPageDTO struct {
	Items []adminUserDTO `json:"items"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
	Total string         `json:"total"`
}

func (h *AdminHandler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	input, ok := parseAdminUsersQuery(r)
	if !ok {
		writeAdminUsersError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	input, err := ValidateAdminList(input)
	if err != nil {
		writeAdminUsersError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	result, err := h.reader.ListAdmin(r.Context(), input)
	if err != nil {
		writeAdminUsersError(w, 500, "internal_error", "Impossible de charger les utilisateurs.")
		return
	}
	items := make([]adminUserDTO, len(result.Items))
	for i, x := range result.Items {
		items[i] = toAdminUserDTO(x)
	}
	w.WriteHeader(200)
	_ = json.NewEncoder(w).Encode(adminUsersPageDTO{Items: items, Page: input.Page, Limit: input.Limit, Total: strconv.FormatInt(result.Total, 10)})
}
func parseAdminUsersQuery(r *http.Request) (AdminListInput, bool) {
	q := r.URL.Query()
	allowed := map[string]bool{"page": true, "limit": true, "q": true, "role": true, "customer_type": true, "active": true}
	for k, v := range q {
		if !allowed[k] || len(v) != 1 {
			return AdminListInput{}, false
		}
	}
	var x AdminListInput
	var err error
	if v := q.Get("page"); v != "" {
		x.Page, err = strconv.Atoi(v)
		if err != nil || canonicalInt(v, x.Page) == false {
			return x, false
		}
	}
	if v := q.Get("limit"); v != "" {
		x.Limit, err = strconv.Atoi(v)
		if err != nil || !canonicalInt(v, x.Limit) {
			return x, false
		}
	}
	x.Search = q.Get("q")
	x.Role = strings.ToUpper(q.Get("role"))
	x.CustomerType = strings.ToUpper(q.Get("customer_type"))
	if v := q.Get("active"); v != "" {
		if v != "true" && v != "false" {
			return x, false
		}
		b := v == "true"
		x.Active = &b
	}
	return x, true
}
func canonicalInt(raw string, value int) bool { return raw == strconv.Itoa(value) && value > 0 }
func toAdminUserDTO(x AdminUser) adminUserDTO {
	d := adminUserDTO{ID: strconv.FormatInt(x.ID, 10), Email: x.Email, FirstName: x.FirstName, LastName: x.LastName, Role: x.Role, CustomerType: x.CustomerType, Active: x.Active, CreatedAt: x.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"), UpdatedAt: x.UpdatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")}
	if x.Company != nil {
		d.Company = &adminCompanyDTO{ID: strconv.FormatInt(x.Company.ID, 10), Name: x.Company.Name}
	}
	return d
}
func writeAdminUsersError(w http.ResponseWriter, status int, code, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
