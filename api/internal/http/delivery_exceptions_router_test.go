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
	"foodshop/api/internal/deliveryexceptions"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type deliveryExceptionRouterManager struct{ calls int }

func (m *deliveryExceptionRouterManager) List(context.Context) ([]deliveryexceptions.Exception, error) {
	m.calls++
	return []deliveryexceptions.Exception{}, nil
}
func (m *deliveryExceptionRouterManager) Create(context.Context, deliveryexceptions.CreateInput) (deliveryexceptions.Exception, error) {
	m.calls++
	return deliveryexceptions.Exception{}, nil
}
func (m *deliveryExceptionRouterManager) Update(context.Context, deliveryexceptions.UpdateInput) (deliveryexceptions.Exception, error) {
	m.calls++
	return deliveryexceptions.Exception{}, nil
}
func (m *deliveryExceptionRouterManager) Delete(context.Context, deliveryexceptions.DeleteInput) error {
	m.calls++
	return nil
}

func TestDeliveryExceptionsRouterAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, method, path, role, csrf, body string
		sessionErr                           error
		status, calls                        int
	}{
		{"get admin", "GET", "/admin/settings/delivery-exceptions", "ADMIN", "", "", nil, 200, 1},
		{"get user", "GET", "/admin/settings/delivery-exceptions", "USER", "", "", nil, 403, 0},
		{"get employee", "GET", "/admin/settings/delivery-exceptions", "EMPLOYEE", "", "", nil, 403, 0},
		{"get anonymous", "GET", "/admin/settings/delivery-exceptions", "", "", "", sessions.ErrInvalidSession, 401, 0},
		{"post admin", "POST", "/admin/settings/delivery-exceptions", "ADMIN", "VALID_CSRF", `{"exception_date":"2026-12-22","available":false}`, nil, 201, 1},
		{"post csrf", "POST", "/admin/settings/delivery-exceptions", "ADMIN", "", `{"exception_date":"2026-12-22","available":false}`, nil, 403, 0},
		{"put admin", "PUT", "/admin/settings/delivery-exceptions/1", "ADMIN", "VALID_CSRF", `{"exception_date":"2026-12-22","available":false,"expected_updated_at":"2026-09-09T10:00:00Z"}`, nil, 200, 1},
		{"delete admin", "DELETE", "/admin/settings/delivery-exceptions/1", "ADMIN", "VALID_CSRF", `{"expected_updated_at":"2026-09-09T10:00:00Z"}`, nil, 204, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := &deliveryExceptionRouterManager{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}, sessionErr: test.sessionErr}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config), ApplicationHandlers{DeliveryExceptions: deliveryexceptions.NewHandler(manager)})
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			if test.method != "GET" {
				request.Header.Set("Content-Type", "application/json")
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			writer := httptest.NewRecorder()
			router.ServeHTTP(writer, request)
			if writer.Code != test.status || manager.calls != test.calls {
				t.Fatalf("code=%d calls=%d body=%s", writer.Code, manager.calls, writer.Body.String())
			}
		})
	}
}
