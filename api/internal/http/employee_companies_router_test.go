package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/companies"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type employeeCompaniesRepositoryStub struct{ calls int }

func (stub *employeeCompaniesRepositoryStub) ListAccessibleEmployeeCompanies(context.Context, int64) ([]companies.EmployeeCompany, error) {
	stub.calls++
	return []companies.EmployeeCompany{}, nil
}

func TestEmployeeCompaniesRouteAuthorizationAndMethod(t *testing.T) {
	for _, test := range []struct {
		name, method, role, customerType string
		cookie                           bool
		status, calls                    int
	}{
		{"employee", http.MethodGet, "EMPLOYEE", "INDIVIDUAL", true, 200, 1},
		{"individual", http.MethodGet, "USER", "INDIVIDUAL", true, 403, 0},
		{"company", http.MethodGet, "USER", "COMPANY", true, 403, 0},
		{"admin", http.MethodGet, "ADMIN", "INDIVIDUAL", true, 403, 0},
		{"anonymous", http.MethodGet, "", "", false, 401, 0},
		{"post", http.MethodPost, "EMPLOYEE", "INDIVIDUAL", true, 405, 0},
		{"put", http.MethodPut, "EMPLOYEE", "INDIVIDUAL", true, 405, 0},
		{"delete", http.MethodDelete, "EMPLOYEE", "INDIVIDUAL", true, 405, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &employeeCompaniesRepositoryStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: test.role, CustomerType: test.customerType}}
			router := employeeCompaniesTestRouter(repository, validator)
			request := httptest.NewRequest(test.method, "/shop/employee-companies", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || repository.calls != test.calls || validator.csrfCalls != 0 {
				t.Fatalf("status=%d calls=%d validate=%d csrf=%d", response.Code, repository.calls, validator.validateCalls, validator.csrfCalls)
			}
			if test.status == http.StatusMethodNotAllowed && response.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("Allow=%q", response.Header().Get("Allow"))
			}
		})
	}
}

func employeeCompaniesTestRouter(repository companies.EmployeeCompanyReader, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	service := companies.NewEmployeeCompaniesService(repository)
	handler := companies.NewEmployeeCompaniesHandler(service, func(ctx context.Context) (companies.EmployeeShopIdentity, bool) {
		identity, ok := auth.IdentityFromContext(ctx)
		return companies.EmployeeShopIdentity{UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType}, ok
	})
	return NewRouter(
		auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil),
		orders.NewHandler(nil), auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config),
		ApplicationHandlers{EmployeeCompanies: handler},
	)
}
