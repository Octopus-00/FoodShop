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
	router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: companies.NewHandler(reader)})
	for _, path := range []string{"/admin/companies/1", "/admin/companies/1/activate", "/admin/companies/1/deactivate"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Fatalf("unexpected route %s status=%d", path, response.Code)
		}
	}
}
