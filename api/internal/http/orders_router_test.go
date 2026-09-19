package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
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

type adminOrderListerDouble struct{ calls, detailCalls int }

type adminOrderValidatorDouble struct{ calls int }

type adminOrderEditorDouble struct{ calls int }

func (editor *adminOrderEditorDouble) AddOrderItem(context.Context, int64, int64, int64, string, time.Time) (orders.OrderDetail, error) {
	editor.calls++
	return adminOrderEditResult(), nil
}
func (editor *adminOrderEditorDouble) UpdateOrderItem(context.Context, int64, int64, int64, string, time.Time) (orders.OrderDetail, error) {
	editor.calls++
	return adminOrderEditResult(), nil
}
func (editor *adminOrderEditorDouble) RemoveOrderItem(context.Context, int64, int64, int64, time.Time) (orders.OrderDetail, error) {
	editor.calls++
	return adminOrderEditResult(), nil
}

func adminOrderEditResult() orders.OrderDetail {
	kind := orders.OrderCustomerTypeIndividual
	return orders.OrderDetail{Order: orders.Order{CustomerType: &kind}}
}

func (validator *adminOrderValidatorDouble) ValidateOrder(context.Context, int64, int64) error {
	validator.calls++
	return nil
}

func (lister *adminOrderListerDouble) ListAdminOrders(context.Context, orders.AdminOrderFilter) (orders.AdminOrderPage, error) {
	lister.calls++
	return orders.AdminOrderPage{Items: []orders.AdminOrderSummary{}, Page: 1, Limit: 40}, nil
}

func (lister *adminOrderListerDouble) ListAdminOrdersCursor(context.Context, orders.AdminOrderCursorFilter) (orders.AdminOrderCursorPage, error) {
	lister.calls++
	return orders.AdminOrderCursorPage{Items: []orders.AdminOrderSummary{}, Limit: 40}, nil
}

func (lister *adminOrderListerDouble) FindAdminOrderDetail(context.Context, int64) (orders.OrderDetail, error) {
	lister.detailCalls++
	kind := orders.OrderCustomerTypeIndividual
	return orders.OrderDetail{Order: orders.Order{CustomerType: &kind}}, nil
}

func TestRouterAdminOrdersAuthorization(t *testing.T) {
	for _, test := range []struct {
		name, role string
		cookie     bool
		status     int
		calls      int
	}{
		{"admin", "ADMIN", true, 200, 1},
		{"individual", "USER", true, 403, 0},
		{"company", "USER", true, 403, 0},
		{"employee", "EMPLOYEE", true, 403, 0},
		{"anonymous", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			lister := &adminOrderListerDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: "INDIVIDUAL"}}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}, lister), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config))
			request := httptest.NewRequest(http.MethodGet, "/admin/orders", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || lister.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", response.Code, lister.calls)
			}
		})
	}
}

func TestRouterAdminOrdersCursorAuthorization(t *testing.T) {
	for _, test := range []struct {
		name, role    string
		cookie        bool
		status, calls int
	}{
		{"admin", "ADMIN", true, 200, 1},
		{"user", "USER", true, 403, 0},
		{"employee", "EMPLOYEE", true, 403, 0},
		{"anonymous", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			lister := &adminOrderListerDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: "INDIVIDUAL"}}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}, lister), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config))
			request := httptest.NewRequest(http.MethodGet, "/admin/orders?mode=cursor", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || lister.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", response.Code, lister.calls)
			}
		})
	}
}

func TestRouterAdminOrderDetailAuthorization(t *testing.T) {
	for _, test := range []struct {
		name, role    string
		cookie        bool
		status, calls int
	}{{"admin", "ADMIN", true, 200, 1}, {"user", "USER", true, 403, 0}, {"employee", "EMPLOYEE", true, 403, 0}, {"anonymous", "", false, 401, 0}} {
		t.Run(test.name, func(t *testing.T) {
			reader := &adminOrderListerDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}, reader), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config))
			request := httptest.NewRequest(http.MethodGet, "/admin/orders/42", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || reader.detailCalls != test.calls {
				t.Fatalf("status/calls=%d/%d", response.Code, reader.detailCalls)
			}
		})
	}
}

func TestRouterAdminOrderValidationRequiresAdminSessionAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{
		{"admin", "ADMIN", "VALID_CSRF", true, 204, 1},
		{"csrf absent", "ADMIN", "", true, 403, 0},
		{"user", "USER", "VALID_CSRF", true, 403, 0},
		{"company", "USER", "VALID_CSRF", true, 403, 0},
		{"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0},
		{"anonymous", "", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &adminOrderListerDouble{}
			operation := &adminOrderValidatorDouble{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: test.role, CustomerType: "INDIVIDUAL"}}
			config := auth.CookieConfig{LocalHTTP: true}
			handler := orders.NewAdminHandler(&orderProcessorDouble{}, reader, operation)
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), handler, auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config))
			request := httptest.NewRequest(http.MethodPost, "/admin/orders/42/validate", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || operation.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", response.Code, operation.calls)
			}
		})
	}
}

func TestRouterAdminOrderEditingRequiresAdminSessionCSRFAndStrictJSON(t *testing.T) {
	validBody := `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`
	for _, test := range []struct {
		name, role, csrf, body string
		cookie                 bool
		status, calls          int
	}{
		{"admin", "ADMIN", "VALID_CSRF", validBody, true, 200, 1},
		{"csrf absent", "ADMIN", "", validBody, true, 403, 0},
		{"user", "USER", "VALID_CSRF", validBody, true, 403, 0},
		{"anonymous", "", "", validBody, false, 401, 0},
		{"unknown field", "ADMIN", "VALID_CSRF", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z","price":1}`, true, 400, 0},
		{"duplicate field", "ADMIN", "VALID_CSRF", `{"product_id":"70","product_id":"71","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`, true, 400, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			editor := &adminOrderEditorDouble{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: test.role}}
			config := auth.CookieConfig{LocalHTTP: true}
			handler := orders.NewAdminHandler(&orderProcessorDouble{}, &adminOrderListerDouble{}, &adminOrderValidatorDouble{}).WithAdminOrderEditor(editor)
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), handler, auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config))
			request := httptest.NewRequest(http.MethodPost, "/admin/orders/42/items", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || editor.calls != test.calls {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, editor.calls, response.Body.String())
			}
		})
	}
}

func TestRouterAdminOrderEditRouteMethods(t *testing.T) {
	for _, test := range []struct{ method, path, body string }{
		{http.MethodPost, "/admin/orders/42/items", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`},
		{http.MethodPatch, "/admin/orders/42/items/8", `{"quantity":"5","expected_updated_at":"2026-09-07T10:00:00Z"}`},
		{http.MethodDelete, "/admin/orders/42/items/8", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`},
	} {
		t.Run(test.method, func(t *testing.T) {
			editor := &adminOrderEditorDouble{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: "ADMIN"}}
			config := auth.CookieConfig{LocalHTTP: true}
			handler := orders.NewAdminHandler(&orderProcessorDouble{}, &adminOrderListerDouble{}, &adminOrderValidatorDouble{}).WithAdminOrderEditor(editor)
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), handler, auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config))
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-CSRF-Token", "VALID_CSRF")
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != 200 || editor.calls != 1 {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, editor.calls, response.Body.String())
			}
		})
	}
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
		{method: http.MethodGet, path: "/orders/checkout", status: http.StatusUnauthorized},
		{method: http.MethodPut, path: "/orders/checkout", status: http.StatusMethodNotAllowed, allow: "GET, HEAD, POST"},
		{method: http.MethodDelete, path: "/orders/checkout", status: http.StatusMethodNotAllowed, allow: "GET, HEAD, POST"},
		{method: http.MethodGet, path: "/orders/unknown", status: http.StatusUnauthorized},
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
		catalog.NewHandler(nil, nil),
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
