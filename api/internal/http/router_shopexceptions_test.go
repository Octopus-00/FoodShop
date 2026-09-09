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
	"foodshop/api/internal/shopexceptions"
	"foodshop/api/internal/subcategories"
)

type shopExceptionManagerDouble struct{ listCalls, createCalls, updateCalls, deleteCalls int }

func (manager *shopExceptionManagerDouble) List(context.Context) ([]shopexceptions.Exception, error) {
	manager.listCalls++
	return []shopexceptions.Exception{}, nil
}
func (manager *shopExceptionManagerDouble) Create(context.Context, shopexceptions.CreateInput) (shopexceptions.Exception, error) {
	manager.createCalls++
	return shopexceptions.Exception{Ranges: []shopexceptions.Range{}}, nil
}
func (manager *shopExceptionManagerDouble) Update(context.Context, shopexceptions.UpdateInput) (shopexceptions.Exception, error) {
	manager.updateCalls++
	return shopexceptions.Exception{Ranges: []shopexceptions.Range{}}, nil
}
func (manager *shopExceptionManagerDouble) Delete(context.Context, shopexceptions.DeleteInput) error {
	manager.deleteCalls++
	return nil
}

type shopExceptionSessionDouble struct {
	identity                 sessions.Identity
	sessionErr               error
	validates, csrfValidates int
}

func (validator *shopExceptionSessionDouble) Validate(context.Context, string) (sessions.Identity, error) {
	validator.validates++
	return validator.identity, validator.sessionErr
}
func (validator *shopExceptionSessionDouble) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	validator.csrfValidates++
	if validator.sessionErr != nil {
		return sessions.Identity{}, validator.sessionErr
	}
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return validator.identity, nil
}

func newShopExceptionRouter(manager *shopExceptionManagerDouble, validator *shopExceptionSessionDouble) *http.ServeMux {
	cookies := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(auth.NewHandler(nil, nil, cookies), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cookies), auth.RequireMutationAuthentication(validator, cookies), ApplicationHandlers{ShopExceptions: shopexceptions.NewHandler(manager)})
}

func shopExceptionRequest(method, path, csrf string) *http.Request {
	body := ""
	switch method {
	case "POST":
		body = `{"exception_date":"2026-12-24","reason":null,"ranges":[]}`
	case "PUT":
		body = `{"exception_date":"2026-12-24","reason":null,"ranges":[],"expected_updated_at":"2026-09-10T08:00:00Z"}`
	case "DELETE":
		body = `{"expected_updated_at":"2026-09-10T08:00:00Z"}`
	}
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	return request
}

func TestRouterShopExceptionsAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, method, role, csrf string
		sessionErr               error
		status, calls            int
	}{
		{"admin get", "GET", "ADMIN", "", nil, 200, 1}, {"individual get", "GET", "USER", "", nil, 403, 0}, {"employee get", "GET", "EMPLOYEE", "", nil, 403, 0}, {"anonymous get", "GET", "", "", sessions.ErrInvalidSession, 401, 0},
		{"admin post", "POST", "ADMIN", "VALID_CSRF", nil, 201, 1}, {"admin post no csrf", "POST", "ADMIN", "", nil, 403, 0}, {"user post", "POST", "USER", "VALID_CSRF", nil, 403, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := &shopExceptionManagerDouble{}
			validator := &shopExceptionSessionDouble{identity: sessions.Identity{Role: test.role}, sessionErr: test.sessionErr}
			writer := httptest.NewRecorder()
			newShopExceptionRouter(manager, validator).ServeHTTP(writer, shopExceptionRequest(test.method, "/admin/settings/company-shop-date-exceptions", test.csrf))
			calls := manager.listCalls + manager.createCalls
			if writer.Code != test.status || calls != test.calls {
				t.Fatalf("status=%d calls=%d body=%s", writer.Code, calls, writer.Body.String())
			}
		})
	}
}

func TestRouterShopExceptionsPutDeleteAndMethods(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		manager := &shopExceptionManagerDouble{}
		validator := &shopExceptionSessionDouble{identity: sessions.Identity{Role: "ADMIN"}}
		writer := httptest.NewRecorder()
		newShopExceptionRouter(manager, validator).ServeHTTP(writer, shopExceptionRequest(method, "/admin/settings/company-shop-date-exceptions/7", "VALID_CSRF"))
		expected := 200
		calls := manager.updateCalls
		if method == "DELETE" {
			expected = 204
			calls = manager.deleteCalls
		}
		if writer.Code != expected || calls != 1 {
			t.Fatalf("method=%s status=%d calls=%d", method, writer.Code, calls)
		}
	}
	manager := &shopExceptionManagerDouble{}
	validator := &shopExceptionSessionDouble{}
	writer := httptest.NewRecorder()
	newShopExceptionRouter(manager, validator).ServeHTTP(writer, httptest.NewRequest("PATCH", "/admin/settings/company-shop-date-exceptions/7", nil))
	if writer.Code != 405 || validator.validates != 0 || validator.csrfValidates != 0 {
		t.Fatalf("status=%d", writer.Code)
	}
}
