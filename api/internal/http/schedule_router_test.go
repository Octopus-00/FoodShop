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
	"foodshop/api/internal/schedule"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type scheduleRouterManager struct{ calls int }

func (manager *scheduleRouterManager) Get(context.Context) (schedule.Schedule, error) {
	manager.calls++
	return schedule.Schedule{Timezone: "Europe/Zurich", Version: time.Now(), Days: sevenScheduleDays()}, nil
}
func (manager *scheduleRouterManager) Update(context.Context, schedule.UpdateInput) (schedule.Schedule, error) {
	manager.calls++
	return schedule.Schedule{Timezone: "Europe/Zurich", Version: time.Now(), Days: sevenScheduleDays()}, nil
}
func sevenScheduleDays() []schedule.Day {
	days := make([]schedule.Day, 7)
	for i := range days {
		days[i] = schedule.Day{DayOfWeek: int16(i + 1), Ranges: []schedule.Range{}}
	}
	return days
}

func TestScheduleRouterAuthorizationAndCSRF(t *testing.T) {
	valid := `{"expected_version":"2026-09-09T12:00:00Z","days":[{"day_of_week":1,"ranges":[]},{"day_of_week":2,"ranges":[]},{"day_of_week":3,"ranges":[]},{"day_of_week":4,"ranges":[]},{"day_of_week":5,"ranges":[]},{"day_of_week":6,"ranges":[]},{"day_of_week":7,"ranges":[]}]}`
	tests := []struct {
		name, method, role, csrf string
		sessionErr               error
		status, calls            int
	}{
		{"get admin", "GET", "ADMIN", "", nil, 200, 1}, {"get individual", "GET", "USER", "", nil, 403, 0}, {"get employee", "GET", "EMPLOYEE", "", nil, 403, 0}, {"get anonymous", "GET", "", "", sessions.ErrInvalidSession, 401, 0},
		{"put admin", "PUT", "ADMIN", "VALID_CSRF", nil, 200, 1}, {"put no csrf", "PUT", "ADMIN", "", nil, 403, 0}, {"put user", "PUT", "USER", "VALID_CSRF", nil, 403, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := &scheduleRouterManager{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}, sessionErr: test.sessionErr}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config), ApplicationHandlers{Schedule: schedule.NewHandler(manager)})
			body := ""
			if test.method == "PUT" {
				body = valid
			}
			request := httptest.NewRequest(test.method, "/admin/settings/company-shop-schedule", strings.NewReader(body))
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			if test.method == "PUT" {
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
