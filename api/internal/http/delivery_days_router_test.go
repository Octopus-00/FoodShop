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
	"foodshop/api/internal/deliverydays"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type deliveryDaysRouterManager struct{ calls int }

func (manager *deliveryDaysRouterManager) Get(context.Context) (deliverydays.Configuration, error) {
	manager.calls++
	return deliverydays.Configuration{Version: time.Now(), Days: sevenDeliveryDays()}, nil
}
func (manager *deliveryDaysRouterManager) Update(context.Context, deliverydays.UpdateInput) (deliverydays.Configuration, error) {
	manager.calls++
	return deliverydays.Configuration{Version: time.Now(), Days: sevenDeliveryDays()}, nil
}
func sevenDeliveryDays() []deliverydays.Day {
	days := make([]deliverydays.Day, 7)
	for index := range days {
		days[index] = deliverydays.Day{DayOfWeek: int16(index + 1), Active: index == 1 || index == 3}
	}
	return days
}

func TestDeliveryDaysRouterAuthorizationAndCSRF(t *testing.T) {
	valid := `{"expected_version":"2026-09-09T12:00:00Z","days":[{"day_of_week":1,"active":false},{"day_of_week":2,"active":true},{"day_of_week":3,"active":false},{"day_of_week":4,"active":true},{"day_of_week":5,"active":false},{"day_of_week":6,"active":false},{"day_of_week":7,"active":false}]}`
	tests := []struct {
		name, method, role, csrf string
		sessionErr               error
		status, calls            int
	}{
		{"get admin", "GET", "ADMIN", "", nil, 200, 1},
		{"get individual", "GET", "USER", "", nil, 403, 0},
		{"get company", "GET", "USER", "", nil, 403, 0},
		{"get employee", "GET", "EMPLOYEE", "", nil, 403, 0},
		{"get anonymous", "GET", "", "", sessions.ErrInvalidSession, 401, 0},
		{"put admin", "PUT", "ADMIN", "VALID_CSRF", nil, 200, 1},
		{"put no csrf", "PUT", "ADMIN", "", nil, 403, 0},
		{"put individual", "PUT", "USER", "VALID_CSRF", nil, 403, 0},
		{"put company", "PUT", "USER", "VALID_CSRF", nil, 403, 0},
		{"put employee", "PUT", "EMPLOYEE", "VALID_CSRF", nil, 403, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := &deliveryDaysRouterManager{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}, sessionErr: test.sessionErr}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config), ApplicationHandlers{DeliveryDays: deliverydays.NewHandler(manager)})
			body := ""
			if test.method == http.MethodPut {
				body = valid
			}
			request := httptest.NewRequest(test.method, "/admin/settings/delivery-days", strings.NewReader(body))
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			if test.method == http.MethodPut {
				request.Header.Set("Content-Type", "application/json")
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			writer := httptest.NewRecorder()
			router.ServeHTTP(writer, request)
			if writer.Code != test.status || manager.calls != test.calls {
				t.Fatalf("code=%d calls=%d", writer.Code, manager.calls)
			}
		})
	}
}
