package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type shopAccessRouterDouble struct {
	status    orders.CompanyShopStatus
	err       error
	companyID *int64
}

func (double *shopAccessRouterDouble) Status(_ context.Context, _ sessions.Identity, companyID *int64) (orders.CompanyShopStatus, error) {
	double.companyID = companyID
	return double.status, double.err
}
func (double *shopAccessRouterDouble) AuthorizeCatalog(_ context.Context, _ sessions.Identity, companyID *int64) error {
	double.companyID = companyID
	return double.err
}

func newAuthoritativeCatalogRouter(service *catalogRouterService, access *shopAccessRouterDouble, identity sessions.Identity) *http.ServeMux {
	cookie := auth.CookieConfig{LocalHTTP: true}
	validator := &categorySessionDouble{identity: identity}
	return NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(service, service), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
		auth.RequireAuthentication(validator, cookie), auth.RequireMutationAuthentication(validator, cookie),
		ApplicationHandlers{Shop: orders.NewShopStatusHandler(access)})
}

func TestAuthoritativeShopStatusRoute(t *testing.T) {
	access := &shopAccessRouterDouble{status: orders.CompanyShopStatus{Open: true, Timezone: "Europe/Zurich"}}
	router := newAuthoritativeCatalogRouter(&catalogRouterService{}, access, sessions.Identity{UserID: 7, Role: "USER", CustomerType: "COMPANY"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, catalogRouterRequest(http.MethodGet, "/shop/company-status"))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(response.Body.String(), `"open":true`) || access.companyID != nil {
		t.Fatalf("status=%d body=%s company=%v", response.Code, response.Body.String(), access.companyID)
	}
}

func TestAuthoritativeShopBlocksEveryCatalogSurfaceWithoutDataLeak(t *testing.T) {
	for _, path := range []string{"/catalog/categories", "/catalog/products", "/catalog/products/1/image", "/catalog/products/1/image/320", "/catalog/cart/validate"} {
		t.Run(path, func(t *testing.T) {
			catalogService := &catalogRouterService{}
			access := &shopAccessRouterDouble{err: orders.ErrCompanyShopClosed}
			router := newAuthoritativeCatalogRouter(catalogService, access, sessions.Identity{UserID: 8, Role: "USER", CustomerType: "COMPANY"})
			response := httptest.NewRecorder()
			request := catalogRouterRequest(http.MethodGet, path)
			if path == "/catalog/cart/validate" {
				request = cartValidationRouterRequest(path, "VALID_CSRF")
			}
			router.ServeHTTP(response, request)
			body := response.Body.String()
			if response.Code != 409 || catalogService.categoriesCalls+catalogService.productsCalls+catalogService.imageCalls+catalogService.validationCalls != 0 ||
				!strings.Contains(body, "company_shop_closed") || strings.Contains(body, "product") || strings.Contains(body, "price") || strings.Contains(body, "promotion") {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, catalogService.categoriesCalls+catalogService.productsCalls+catalogService.imageCalls, body)
			}
		})
	}
}

func TestAuthoritativeEmployeeCartValidationUsesCompanyContext(t *testing.T) {
	identity := sessions.Identity{UserID: 7, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	service := &catalogRouterService{}
	access := &shopAccessRouterDouble{}
	response := httptest.NewRecorder()
	newAuthoritativeCatalogRouter(service, access, identity).ServeHTTP(response,
		cartValidationRouterRequest("/catalog/cart/validate?company_id=9007199254740993", "VALID_CSRF"))
	if response.Code != 200 || service.validationCalls != 1 || access.companyID == nil || *access.companyID != 9007199254740993 {
		t.Fatalf("status/calls/company=%d/%d/%v", response.Code, service.validationCalls, access.companyID)
	}
}

func TestAuthoritativeEmployeeCatalogContext(t *testing.T) {
	identity := sessions.Identity{UserID: 7, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	for _, test := range []struct {
		name, query string
		err         error
		status      int
		calls       int
	}{
		{"missing", "", orders.ErrCompanyContextRequired, 400, 0},
		{"unauthorized", "?company_id=9", orders.ErrCompanyShopAccessDenied, 403, 0},
		{"open", "?company_id=9&lang=de", nil, 200, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &catalogRouterService{}
			access := &shopAccessRouterDouble{err: test.err}
			response := httptest.NewRecorder()
			newAuthoritativeCatalogRouter(service, access, identity).ServeHTTP(response,
				catalogRouterRequest(http.MethodGet, "/catalog/categories"+test.query))
			if response.Code != test.status || service.categoriesCalls != test.calls ||
				(test.name == "open" && service.categoriesLang != catalog.LanguageDE) {
				t.Fatalf("status/calls=%d/%d", response.Code, service.categoriesCalls)
			}
		})
	}
}

func TestAuthoritativeEmployeeReachesEveryCatalogSurfaceWithCompanyContext(t *testing.T) {
	identity := sessions.Identity{UserID: 7, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}
	for _, path := range []string{
		"/catalog/categories?company_id=9",
		"/catalog/products?company_id=9",
		"/catalog/products/1/image?company_id=9",
		"/catalog/products/1/image/320?company_id=9",
	} {
		t.Run(path, func(t *testing.T) {
			service := &catalogRouterService{}
			access := &shopAccessRouterDouble{}
			response := httptest.NewRecorder()
			newAuthoritativeCatalogRouter(service, access, identity).ServeHTTP(response,
				catalogRouterRequest(http.MethodGet, path))
			if response.Code != http.StatusOK || service.categoriesCalls+service.productsCalls+service.imageCalls != 1 ||
				access.companyID == nil || *access.companyID != 9 {
				t.Fatalf("status/calls/company=%d/%d/%v", response.Code,
					service.categoriesCalls+service.productsCalls+service.imageCalls, access.companyID)
			}
		})
	}
}

func TestAuthoritativeIndividualCatalogRemainsAvailable(t *testing.T) {
	service := &catalogRouterService{}
	access := &shopAccessRouterDouble{}
	response := httptest.NewRecorder()
	newAuthoritativeCatalogRouter(service, access, sessions.Identity{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"}).ServeHTTP(
		response, catalogRouterRequest(http.MethodGet, "/catalog/products"))
	if response.Code != 200 || service.productsCalls != 1 {
		t.Fatalf("status/calls=%d/%d", response.Code, service.productsCalls)
	}
}
