package http

import (
	"context"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/companies"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type companiesReaderStub struct{ calls int }

func (s *companiesReaderStub) List(context.Context, companies.ListInput) (companies.ListResult, error) {
	s.calls++
	return companies.ListResult{Items: []companies.Company{}}, nil
}

type companiesCreatorStub struct{ calls int }

func (s *companiesCreatorStub) Create(context.Context, companies.AdminActor, companies.CreateInput) (companies.CreatedCompany, error) {
	s.calls++
	return companies.CreatedCompany{ID: 1, Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse", Active: true, MainAccount: companies.CreatedMainAccount{ID: 2, Email: "a@example.invalid", FirstName: "A", LastName: "B", Active: true}}, nil
}

type companiesDetailStub struct{ gets, updates int }

type companiesActivationStub struct{ calls int }

type companiesEmployeesStub struct{ lists, creates, activates, deactivates int }

func (s *companiesEmployeesStub) List(context.Context, companies.AdminActor, int64) ([]companies.EmployeeAssociation, error) {
	s.lists++
	return []companies.EmployeeAssociation{}, nil
}

func (s *companiesEmployeesStub) Associate(context.Context, companies.AdminActor, int64, int64) (companies.EmployeeAssociation, error) {
	s.creates++
	return companies.EmployeeAssociation{Employee: companies.AssociatedEmployee{ID: 2, FirstName: "A", LastName: "B", Email: "a@example.invalid", Active: true}, Active: true}, nil
}
func (s *companiesEmployeesStub) Deactivate(context.Context, companies.AdminActor, int64, int64, time.Time) error {
	s.deactivates++
	return nil
}
func (s *companiesEmployeesStub) Activate(context.Context, companies.AdminActor, int64, int64, time.Time) error {
	s.activates++
	return nil
}

func (s *companiesActivationStub) Deactivate(context.Context, companies.AdminActor, int64, time.Time) error {
	s.calls++
	return nil
}
func (s *companiesActivationStub) Activate(context.Context, companies.AdminActor, int64, time.Time) error {
	s.calls++
	return nil
}

func (s *companiesDetailStub) Get(context.Context, companies.AdminActor, int64) (companies.CreatedCompany, error) {
	s.gets++
	return companyDetailResult(), nil
}

func (s *companiesDetailStub) Update(context.Context, companies.AdminActor, int64, companies.UpdateInput) (companies.CreatedCompany, error) {
	s.updates++
	return companyDetailResult(), nil
}

func companyDetailResult() companies.CreatedCompany {
	return companies.CreatedCompany{ID: 1, Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse", Active: true, MainAccount: companies.CreatedMainAccount{ID: 2, Email: "a@example.invalid", FirstName: "A", LastName: "B", Active: true}}
}
func TestAdminCompaniesAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role    string
		cookie        bool
		err           error
		status, calls int
	}{{"admin", "ADMIN", true, nil, 200, 1}, {"individual", "USER", true, nil, 403, 0}, {"company", "USER", true, nil, 403, 0}, {"employee", "EMPLOYEE", true, nil, 403, 0}, {"anonymous", "", false, nil, 401, 0}, {"invalid", "", true, sessions.ErrInvalidSession, 401, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			reader := &companiesReaderStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: tc.role}, sessionErr: tc.err}
			cfg := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: companies.NewHandler(reader)})
			request := httptest.NewRequest("GET", "/admin/companies", nil)
			if tc.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, request)
			if w.Code != tc.status || reader.calls != tc.calls || validator.csrfCalls != 0 {
				t.Fatalf("status=%d calls=%d csrf=%d", w.Code, reader.calls, validator.csrfCalls)
			}
		})
	}
}

func TestAdminCompaniesCreateAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{
		{"admin", "ADMIN", "VALID_CSRF", true, 201, 1},
		{"missing_csrf", "ADMIN", "", true, 403, 0},
		{"user", "USER", "VALID_CSRF", true, 403, 0},
		{"anonymous", "", "VALID_CSRF", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			creator := &companiesCreatorStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := companies.NewHandler(&companiesReaderStub{}).WithCreate(creator, func(ctx context.Context) (companies.AdminActor, bool) {
				identity, ok := auth.IdentityFromContext(ctx)
				return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
			})
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: handler})
			request := httptest.NewRequest(http.MethodPost, "/admin/companies", strings.NewReader(`{"main_account":{"email":"a@example.invalid","password":"1234567890","first_name":"A","last_name":"B"},"company":{"name":"Company","address":"Rue","postal_code":"1000","locality":"Lausanne","country":"Suisse"}}`))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || creator.calls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, creator.calls)
			}
		})
	}
}

func TestAdminCompaniesMethodMatrix(t *testing.T) {
	reader := &companiesReaderStub{}
	cfg := auth.CookieConfig{LocalHTTP: true}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "ADMIN"}}
	handler := companies.NewHandler(reader).WithDetailUpdate(&companiesDetailStub{}, func(ctx context.Context) (companies.AdminActor, bool) {
		identity, ok := auth.IdentityFromContext(ctx)
		return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
	}).WithActivation(&companiesActivationStub{})
	router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: handler})
	for _, path := range []string{"/admin/companies/1/activate", "/admin/companies/1/deactivate"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("unexpected route %s status=%d", path, response.Code)
		}
	}
}

func TestAdminCompanyEmployeesAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, method, role, csrf string
		cookie                   bool
		status, lists, creates   int
	}{
		{"admin_get", "GET", "ADMIN", "", true, 200, 1, 0},
		{"individual_get", "GET", "USER", "", true, 403, 0, 0},
		{"company_get", "GET", "USER", "", true, 403, 0, 0},
		{"employee_get", "GET", "EMPLOYEE", "", true, 403, 0, 0},
		{"anonymous_get", "GET", "", "", false, 401, 0, 0},
		{"admin_post", "POST", "ADMIN", "VALID_CSRF", true, 201, 0, 1},
		{"missing_csrf", "POST", "ADMIN", "", true, 403, 0, 0},
		{"individual_post", "POST", "USER", "VALID_CSRF", true, 403, 0, 0},
		{"employee_post", "POST", "EMPLOYEE", "VALID_CSRF", true, 403, 0, 0},
		{"anonymous_post", "POST", "", "VALID_CSRF", false, 401, 0, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			employees := &companiesEmployeesStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := companies.NewHandler(&companiesReaderStub{}).WithDetailUpdate(&companiesDetailStub{}, func(ctx context.Context) (companies.AdminActor, bool) {
				identity, ok := auth.IdentityFromContext(ctx)
				return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
			}).WithEmployees(employees)
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: handler})
			var body *strings.Reader
			if test.method == "POST" {
				body = strings.NewReader(`{"employee_user_id":"2"}`)
			} else {
				body = strings.NewReader("")
			}
			request := httptest.NewRequest(test.method, "/admin/companies/1/employees", body)
			if test.method == "POST" {
				request.Header.Set("Content-Type", "application/json")
			}
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || employees.lists != test.lists || employees.creates != test.creates {
				t.Fatalf("status=%d lists=%d creates=%d", response.Code, employees.lists, employees.creates)
			}
		})
	}
}

func TestAdminCompanyEmployeeLifecycleAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf, action string
		cookie                   bool
		status, calls            int
	}{
		{"admin_deactivate", "ADMIN", "VALID_CSRF", "deactivate", true, 204, 1},
		{"admin_activate", "ADMIN", "VALID_CSRF", "activate", true, 204, 1},
		{"missing_csrf", "ADMIN", "", "deactivate", true, 403, 0},
		{"individual", "USER", "VALID_CSRF", "activate", true, 403, 0},
		{"employee", "EMPLOYEE", "VALID_CSRF", "activate", true, 403, 0},
		{"anonymous", "", "VALID_CSRF", "activate", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			employees := &companiesEmployeesStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := companies.NewHandler(&companiesReaderStub{}).WithDetailUpdate(&companiesDetailStub{}, func(ctx context.Context) (companies.AdminActor, bool) {
				identity, ok := auth.IdentityFromContext(ctx)
				return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
			}).WithEmployees(employees)
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: handler})
			request := httptest.NewRequest(http.MethodPost, "/admin/companies/1/employees/2/"+test.action, strings.NewReader(`{"expected_updated_at":"2026-09-09T12:00:00Z"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			calls := employees.activates + employees.deactivates
			if response.Code != test.status || calls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, calls)
			}
		})
	}
}

func TestAdminCompanyActivationAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{
		{"admin", "ADMIN", "VALID_CSRF", true, 204, 1},
		{"missing_csrf", "ADMIN", "", true, 403, 0},
		{"individual", "USER", "VALID_CSRF", true, 403, 0},
		{"company", "USER", "VALID_CSRF", true, 403, 0},
		{"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0},
		{"anonymous", "", "VALID_CSRF", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			activation := &companiesActivationStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := companies.NewHandler(&companiesReaderStub{}).WithDetailUpdate(&companiesDetailStub{}, func(ctx context.Context) (companies.AdminActor, bool) {
				identity, ok := auth.IdentityFromContext(ctx)
				return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
			}).WithActivation(activation)
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: handler})
			request := httptest.NewRequest(http.MethodPost, "/admin/companies/1/deactivate", strings.NewReader(`{"expected_updated_at":"2026-09-09T12:00:00Z"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || activation.calls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, activation.calls)
			}
		})
	}
}

func TestAdminCompanyDetailAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, method, role, csrf string
		cookie                   bool
		status, gets, updates    int
	}{
		{"admin_get", "GET", "ADMIN", "", true, 200, 1, 0},
		{"user_get", "GET", "USER", "", true, 403, 0, 0},
		{"anonymous_get", "GET", "", "", false, 401, 0, 0},
		{"admin_put", "PUT", "ADMIN", "VALID_CSRF", true, 200, 0, 1},
		{"missing_csrf", "PUT", "ADMIN", "", true, 403, 0, 0},
		{"employee_put", "PUT", "EMPLOYEE", "VALID_CSRF", true, 403, 0, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			detail := &companiesDetailStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := companies.NewHandler(&companiesReaderStub{}).WithDetailUpdate(detail, func(ctx context.Context) (companies.AdminActor, bool) {
				identity, ok := auth.IdentityFromContext(ctx)
				return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
			})
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: handler})
			var body *strings.Reader
			if test.method == "PUT" {
				body = strings.NewReader(`{"name":"Company","email":null,"phone":null,"address":"Rue","postal_code":"1000","locality":"Lausanne","country":"Suisse","expected_updated_at":"2026-09-09T12:00:00Z"}`)
			} else {
				body = strings.NewReader("")
			}
			request := httptest.NewRequest(test.method, "/admin/companies/1", body)
			if test.method == "PUT" {
				request.Header.Set("Content-Type", "application/json")
			}
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || detail.gets != test.gets || detail.updates != test.updates {
				t.Fatalf("status=%d gets=%d updates=%d", response.Code, detail.gets, detail.updates)
			}
		})
	}
}
