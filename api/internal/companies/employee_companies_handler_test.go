package companies_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/companies"
	"foodshop/api/internal/sessions"
)

type employeeCompaniesListerStub struct {
	items    []companies.EmployeeCompany
	err      error
	identity companies.EmployeeShopIdentity
	calls    int
}

func (stub *employeeCompaniesListerStub) List(_ context.Context, identity companies.EmployeeShopIdentity) ([]companies.EmployeeCompany, error) {
	stub.calls++
	stub.identity = identity
	return stub.items, stub.err
}

type employeeCompaniesValidator struct{ identity sessions.Identity }

func (validator employeeCompaniesValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return validator.identity, nil
}

func TestEmployeeCompaniesHandlerContractAndAuthentication(t *testing.T) {
	identity := sessions.Identity{UserID: 42, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	lister := &employeeCompaniesListerStub{items: []companies.EmployeeCompany{
		{CompanyID: 9007199254740993, Name: "Entreprise A"},
		{CompanyID: 9223372036854775807, Name: "Entreprise B"},
	}}
	handler := employeeCompaniesProtectedHandler(lister, identity)

	request := httptest.NewRequest(http.MethodGet, "/shop/employee-companies", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || lister.calls != 0 {
		t.Fatalf("anonyme status=%d calls=%d", response.Code, lister.calls)
	}

	request = httptest.NewRequest(http.MethodGet, "/shop/employee-companies", nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || lister.calls != 1 ||
		lister.identity != (companies.EmployeeShopIdentity{UserID: 42, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}) {
		t.Fatalf("status=%d headers=%v calls=%d identity=%+v", response.Code, response.Header(), lister.calls, lister.identity)
	}
	for _, fragment := range []string{`"company_id":"9007199254740993"`, `"company_id":"9223372036854775807"`, `"name":"Entreprise A"`} {
		if !strings.Contains(response.Body.String(), fragment) {
			t.Fatalf("réponse=%s", response.Body.String())
		}
	}
}

func TestEmployeeCompaniesHandlerValidationAndErrors(t *testing.T) {
	identity := sessions.Identity{UserID: 42, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	for _, test := range []struct {
		name, target string
		err          error
		status       int
		code         string
		calls        int
	}{
		{"empty", "/shop/employee-companies", nil, 200, `"items":[]`, 1},
		{"query", "/shop/employee-companies?employee_user_id=42", nil, 400, `"code":"invalid_request"`, 0},
		{"forbidden", "/shop/employee-companies", companies.ErrEmployeeCompaniesForbidden, 403, `"code":"forbidden"`, 1},
		{"failure", "/shop/employee-companies", errors.New("SECRET SQL"), 500, `"code":"internal_error"`, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			lister := &employeeCompaniesListerStub{items: []companies.EmployeeCompany{}, err: test.err}
			request := httptest.NewRequest(http.MethodGet, test.target, nil)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
			response := httptest.NewRecorder()
			employeeCompaniesProtectedHandler(lister, identity).ServeHTTP(response, request)
			if response.Code != test.status || lister.calls != test.calls || !strings.Contains(response.Body.String(), test.code) || strings.Contains(response.Body.String(), "SECRET SQL") {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, lister.calls, response.Body.String())
			}
		})
	}
}

func employeeCompaniesProtectedHandler(lister companies.EmployeeCompaniesLister, identity sessions.Identity) http.Handler {
	handler := companies.NewEmployeeCompaniesHandler(lister, func(ctx context.Context) (companies.EmployeeShopIdentity, bool) {
		value, ok := auth.IdentityFromContext(ctx)
		return companies.EmployeeShopIdentity{UserID: value.UserID, Role: value.Role, CustomerType: value.CustomerType}, ok
	})
	return auth.RequireAuthentication(employeeCompaniesValidator{identity: identity}, auth.CookieConfig{LocalHTTP: true})(http.HandlerFunc(handler.List))
}
