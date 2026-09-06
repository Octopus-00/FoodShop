package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type orderProcessorDouble struct {
	calls    int
	ctx      context.Context
	identity orders.CheckoutIdentity
	request  orders.CheckoutRequest
}

func (processor *orderProcessorDouble) Checkout(ctx context.Context, identity orders.CheckoutIdentity, request orders.CheckoutRequest) (orders.OrderDetail, error) {
	processor.calls++
	processor.ctx = ctx
	processor.identity = identity
	processor.request = request
	if identity.Role == "ADMIN" {
		return orders.OrderDetail{}, orders.ErrInvalidCustomerRole
	}
	return orders.OrderDetail{}, nil
}

func TestRouterCheckoutAuthenticationAndCSRF(t *testing.T) {
	tests := []struct {
		name         string
		identity     sessions.Identity
		cookie       bool
		csrf         string
		status       int
		serviceCalls int
	}{
		{name: "without_session", status: http.StatusUnauthorized},
		{name: "csrf_absent", identity: sessions.Identity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, cookie: true, status: http.StatusForbidden},
		{name: "csrf_invalid", identity: sessions.Identity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, cookie: true, csrf: "WRONG", status: http.StatusForbidden},
		{name: "user", identity: sessions.Identity{UserID: 11, Role: "USER", CustomerType: "COMPANY"}, cookie: true, csrf: "VALID_CSRF", status: http.StatusOK, serviceCalls: 1},
		{name: "employee", identity: sessions.Identity{UserID: 30, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, cookie: true, csrf: "VALID_CSRF", status: http.StatusOK, serviceCalls: 1},
		{name: "admin_reaches_service", identity: sessions.Identity{UserID: 1, Role: "ADMIN", CustomerType: "INDIVIDUAL"}, cookie: true, csrf: "VALID_CSRF", status: http.StatusForbidden, serviceCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			processor := &orderProcessorDouble{}
			validator := &categorySessionDouble{identity: test.identity}
			router := newOrdersRouter(processor, validator)
			marker := &struct{ name string }{"checkout-context"}
			request := checkoutRouterRequest(http.MethodPost, test.cookie, test.csrf).WithContext(context.WithValue(context.Background(), checkoutRouterContextKey{}, marker))
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.status || processor.calls != test.serviceCalls {
				t.Fatalf("status = %d, service calls = %d", recorder.Code, processor.calls)
			}
			if test.serviceCalls == 1 {
				wantIdentity := orders.CheckoutIdentity{UserID: test.identity.UserID, Role: test.identity.Role, CustomerType: test.identity.CustomerType}
				if processor.identity != wantIdentity || processor.ctx.Value(checkoutRouterContextKey{}) != marker {
					t.Fatalf("identity = %#v, context marker = %#v", processor.identity, processor.ctx.Value(checkoutRouterContextKey{}))
				}
				if processor.request.IdempotencyKey != "router-key" || len(processor.request.Items) != 1 || processor.request.Items[0].ProductID != 70 {
					t.Fatalf("request = %#v", processor.request)
				}
			}
			if test.csrf == "VALID_CSRF" && test.cookie && validator.csrfCalls != 1 {
				t.Fatalf("CSRF calls = %d", validator.csrfCalls)
			}
			if recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("headers = %#v", recorder.Header())
			}
		})
	}
}

func TestRouterCheckoutMethodsAndUnknownRoute(t *testing.T) {
	for _, test := range []struct {
		method string
		path   string
		status int
		allow  string
	}{
		{method: http.MethodGet, path: "/orders/checkout", status: http.StatusMethodNotAllowed, allow: "POST"},
		{method: http.MethodPut, path: "/orders/checkout", status: http.StatusMethodNotAllowed, allow: "POST"},
		{method: http.MethodDelete, path: "/orders/checkout", status: http.StatusMethodNotAllowed, allow: "POST"},
		{method: http.MethodGet, path: "/orders/unknown", status: http.StatusNotFound},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			processor := &orderProcessorDouble{}
			validator := &categorySessionDouble{}
			recorder := httptest.NewRecorder()
			newOrdersRouter(processor, validator).ServeHTTP(recorder, httptest.NewRequest(test.method, test.path, nil))
			if recorder.Code != test.status || recorder.Header().Get("Allow") != test.allow {
				t.Fatalf("status = %d, Allow = %q", recorder.Code, recorder.Header().Get("Allow"))
			}
			if processor.calls != 0 || validator.validateCalls != 0 || validator.csrfCalls != 0 {
				t.Fatal("middleware or handler reached before ServeMux rejection")
			}
		})
	}
}

type checkoutRouterContextKey struct{}

func newOrdersRouter(processor orders.CheckoutProcessor, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(
		auth.NewHandler(nil, nil, config),
		categories.NewHandler(nil),
		subcategories.NewHandler(nil),
		products.NewHandler(nil),
		promotions.NewHandler(nil),
		orders.NewHandler(processor),
		auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config),
	)
}

func checkoutRouterRequest(method string, cookie bool, csrf string) *http.Request {
	request := httptest.NewRequest(method, "/orders/checkout", strings.NewReader(`{"items":[{"product_id":"70","quantity":"1.000"}]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "router-key")
	if cookie {
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	return request
}
