package orders

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/sessions"
)

type shopStatusProcessorDouble struct {
	status       CompanyShopStatus
	err          error
	companyID    *int64
	catalogCalls int
}

func (double *shopStatusProcessorDouble) Status(_ context.Context, _ sessions.Identity, companyID *int64) (CompanyShopStatus, error) {
	double.companyID = companyID
	return double.status, double.err
}
func (double *shopStatusProcessorDouble) AuthorizeCatalog(_ context.Context, _ sessions.Identity, companyID *int64) error {
	double.companyID = companyID
	double.catalogCalls++
	return double.err
}

type shopSessionValidator struct{ identity sessions.Identity }

func (validator shopSessionValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return validator.identity, nil
}

func authenticatedShopRequest(t *testing.T, identity sessions.Identity, path string, handler http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	config := auth.CookieConfig{LocalHTTP: true}
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.AddCookie(&http.Cookie{Name: config.Name(), Value: "opaque-test-token"})
	response := httptest.NewRecorder()
	auth.RequireAuthentication(shopSessionValidator{identity}, config)(handler).ServeHTTP(response, request)
	return response
}

func TestShopStatusHandlerContract(t *testing.T) {
	double := &shopStatusProcessorDouble{status: CompanyShopStatus{Open: true, Timezone: "Europe/Zurich"}}
	response := authenticatedShopRequest(t, sessions.Identity{UserID: 5, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"},
		"/shop/company-status?company_id=9007199254740993", http.HandlerFunc(NewShopStatusHandler(double).Get))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(response.Body.String(), `"open":true`) || !strings.Contains(response.Body.String(), `"timezone":"Europe/Zurich"`) ||
		double.companyID == nil || *double.companyID != int64(9007199254740993) {
		t.Fatalf("status=%d body=%s company=%v", response.Code, response.Body.String(), double.companyID)
	}
}

func TestShopStatusHandlerPublicErrors(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"context", ErrCompanyContextRequired, 400, "company_context_required"},
		{"individual", ErrCompanyContextNotAllowed, 400, "company_context_not_applicable"},
		{"forbidden", ErrCompanyShopAccessDenied, 403, "forbidden"},
		{"closed", ErrCompanyShopClosed, 409, "company_shop_closed"},
		{"internal", errors.New("SECRET SQL"), 500, "internal_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			double := &shopStatusProcessorDouble{err: test.err}
			response := authenticatedShopRequest(t, sessions.Identity{UserID: 5, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"},
				"/shop/company-status?company_id=7", http.HandlerFunc(NewShopStatusHandler(double).Get))
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) || strings.Contains(response.Body.String(), "SECRET") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestClosedShopStopsCatalogBeforeHandler(t *testing.T) {
	double := &shopStatusProcessorDouble{err: ErrCompanyShopClosed}
	reached := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
	response := authenticatedShopRequest(t, sessions.Identity{UserID: 8, Role: "USER", CustomerType: "COMPANY"},
		"/catalog/products", NewShopStatusHandler(double).RequireCatalogAccess(next))
	if response.Code != 409 || reached || double.catalogCalls != 1 || !strings.Contains(response.Body.String(), "company_shop_closed") {
		t.Fatalf("status=%d reached=%v calls=%d", response.Code, reached, double.catalogCalls)
	}
}

func TestEmployeeCatalogAccessCarriesCompanyAudience(t *testing.T) {
	double := &shopStatusProcessorDouble{}
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		audience, ok := catalogaudience.FromContext(r.Context())
		if !ok || audience != catalogaudience.Company {
			t.Fatalf("audience=%q ok=%t", audience, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	response := authenticatedShopRequest(t, sessions.Identity{UserID: 5, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"},
		"/catalog/products?company_id=9007199254740993", NewShopStatusHandler(double).RequireCatalogAccess(next))
	if response.Code != http.StatusNoContent || !reached || double.catalogCalls != 1 ||
		double.companyID == nil || *double.companyID != int64(9007199254740993) {
		t.Fatalf("status=%d reached=%t calls=%d company=%v", response.Code, reached, double.catalogCalls, double.companyID)
	}
}
