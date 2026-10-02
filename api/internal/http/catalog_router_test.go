package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type catalogRouterService struct {
	categoriesCalls int
	categoriesLang  catalog.Language
	productsCalls   int
	imageCalls      int
	validationCalls int
}

func (s *catalogRouterService) ListCategories(_ context.Context, _ catalogaudience.Audience, language catalog.Language) ([]catalog.Category, error) {
	s.categoriesCalls++
	s.categoriesLang = language
	return []catalog.Category{}, nil
}

func (s *catalogRouterService) ListProducts(_ context.Context, _ catalogaudience.Audience, filter catalog.ProductFilter) (catalog.CatalogProductPage, error) {
	s.productsCalls++
	return catalog.CatalogProductPage{Items: []catalog.CatalogProduct{}, Page: filter.Page, Limit: filter.Limit}, nil
}

func (s *catalogRouterService) GetImage(context.Context, catalogaudience.Audience, int64) (products.ProductImage, error) {
	s.imageCalls++
	return products.ProductImage{ContentType: "image/png", Content: bytes.NewReader([]byte("png")), Size: 3,
		ETag: `"etag"`, Close: func() error { return nil }}, nil
}

func (s *catalogRouterService) GetThumbnail(context.Context, catalogaudience.Audience, int64) (products.ProductImage, error) {
	s.imageCalls++
	return products.ProductImage{ContentType: "image/jpeg", Content: bytes.NewReader([]byte("jpg")), Size: 3,
		ETag: `"thumbnail-etag"`, Close: func() error { return nil }}, nil
}

func (s *catalogRouterService) ValidateCart(context.Context, catalogaudience.Audience, []catalog.CartValidationItem) (catalog.CartValidationResult, error) {
	s.validationCalls++
	return catalog.CartValidationResult{Items: []catalog.CatalogProduct{}, UnavailableProductIDs: []int64{}}, nil
}

func cartValidationRouterRequest(target, csrf string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{"items":[{"product_id":"1","quantity":"1"}]}`))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	request.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	return request
}

func TestCatalogCartValidationRequiresAuthenticationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, customerType, csrf string
		cookie                         bool
		status, calls                  int
	}{
		{"individual", "USER", "INDIVIDUAL", "VALID_CSRF", true, 200, 1},
		{"company", "USER", "COMPANY", "VALID_CSRF", true, 200, 1},
		{"missing csrf", "USER", "INDIVIDUAL", "", true, 403, 0},
		{"admin", "ADMIN", "INDIVIDUAL", "VALID_CSRF", true, 403, 0},
		{"anonymous", "USER", "INDIVIDUAL", "VALID_CSRF", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &catalogRouterService{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: test.customerType}}
			request := cartValidationRouterRequest("/catalog/cart/validate", test.csrf)
			if !test.cookie {
				request.Header.Del("Cookie")
			}
			response := httptest.NewRecorder()
			newCatalogRouter(service, validator).ServeHTTP(response, request)
			if response.Code != test.status || service.validationCalls != test.calls {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, service.validationCalls, response.Body.String())
			}
		})
	}
}

func newCatalogRouter(service *catalogRouterService, validator *categorySessionDouble) *http.ServeMux {
	cookie := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(service, service),
		categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil),
		promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cookie),
		auth.RequireMutationAuthentication(validator, cookie))
}

func catalogRouterRequest(method, target string) *http.Request {
	request := httptest.NewRequest(method, target, nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	return request
}

func TestCatalogRouterProfileAuthorization(t *testing.T) {
	routes := []struct {
		path string
		kind string
	}{{"/catalog/categories", "categories"}, {"/catalog/products", "products"}, {"/catalog/products/1/image", "image"}, {"/catalog/products/1/image/320", "thumbnail"}}
	profiles := []struct {
		name, role, customerType string
		status                   int
		called                   bool
	}{
		{"individual", "USER", "INDIVIDUAL", 200, true},
		{"company", "USER", "COMPANY", 200, true},
		{"employee", "EMPLOYEE", "INDIVIDUAL", 403, false},
		{"admin", "ADMIN", "INDIVIDUAL", 403, false},
		{"unexpected", "USER", "OTHER", 403, false},
	}
	for _, route := range routes {
		for _, profile := range profiles {
			t.Run(route.kind+"_"+profile.name, func(t *testing.T) {
				service := &catalogRouterService{}
				validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: profile.role, CustomerType: profile.customerType}}
				response := httptest.NewRecorder()
				newCatalogRouter(service, validator).ServeHTTP(response, catalogRouterRequest(http.MethodGet, route.path))
				calls := service.categoriesCalls + service.productsCalls + service.imageCalls
				if response.Code != profile.status || (calls == 1) != profile.called || validator.validateCalls != 1 || validator.csrfCalls != 0 {
					t.Fatalf("status/calls/auth/csrf=%d/%d/%d/%d", response.Code, calls, validator.validateCalls, validator.csrfCalls)
				}
				if profile.status == 403 && !strings.Contains(response.Body.String(), `"code":"forbidden"`) {
					t.Fatal("forbidden response missing")
				}
			})
		}
	}
}

func TestCatalogRouterAnonymousIsUnauthorized(t *testing.T) {
	service := &catalogRouterService{}
	validator := &categorySessionDouble{}
	request := httptest.NewRequest(http.MethodGet, "/catalog/products", nil)
	response := httptest.NewRecorder()
	newCatalogRouter(service, validator).ServeHTTP(response, request)
	if response.Code != 401 || service.productsCalls != 0 || validator.validateCalls != 0 || !strings.Contains(response.Body.String(), `"code":"unauthorized"`) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("anonymous catalogue contract incorrect")
	}
}

func TestCatalogRouterInvalidSessionIsUnauthorized(t *testing.T) {
	service := &catalogRouterService{}
	validator := &categorySessionDouble{sessionErr: sessions.ErrInvalidSession}
	response := httptest.NewRecorder()
	newCatalogRouter(service, validator).ServeHTTP(response, catalogRouterRequest(http.MethodGet, "/catalog/categories"))
	if response.Code != 401 || service.categoriesCalls != 0 || validator.validateCalls != 1 || !strings.Contains(response.Body.String(), `"code":"unauthorized"`) {
		t.Fatal("invalid session catalogue contract incorrect")
	}
}

func TestCatalogRouterMethodsHEADAndPaths(t *testing.T) {
	for _, test := range []struct {
		name, method, path string
		status, calls      int
	}{
		{"head categories", "HEAD", "/catalog/categories", 200, 1},
		{"head products", "HEAD", "/catalog/products", 200, 1},
		{"head image", "HEAD", "/catalog/products/1/image", 200, 1},
		{"head thumbnail", "HEAD", "/catalog/products/1/image/320", 200, 1},
		{"post products", "POST", "/catalog/products", 405, 0},
		{"put categories", "PUT", "/catalog/categories", 405, 0},
		{"delete image", "DELETE", "/catalog/products/1/image", 405, 0},
		{"delete thumbnail", "DELETE", "/catalog/products/1/image/320", 405, 0},
		{"categories slash", "GET", "/catalog/categories/", 404, 0},
		{"products slash", "GET", "/catalog/products/", 404, 0},
		{"no product detail", "GET", "/catalog/products/1", 404, 0},
		{"no promotions", "GET", "/catalog/promotions", 404, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &catalogRouterService{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"}}
			response := httptest.NewRecorder()
			newCatalogRouter(service, validator).ServeHTTP(response, catalogRouterRequest(test.method, test.path))
			calls := service.categoriesCalls + service.productsCalls + service.imageCalls
			if response.Code != test.status || calls != test.calls {
				t.Fatalf("status/calls=%d/%d", response.Code, calls)
			}
			if test.status == 405 && response.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("Allow=%q", response.Header().Get("Allow"))
			}
		})
	}
}
