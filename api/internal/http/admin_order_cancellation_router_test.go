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

type adminOrderCancellerDouble struct{ calls int }

func (canceller *adminOrderCancellerDouble) CancelOrder(context.Context, int64, int64, time.Time) error {
	canceller.calls++
	return nil
}

func TestRouterAdminOrderCancellationRequiresAdminSessionAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{
		{"admin", "ADMIN", "VALID_CSRF", true, 204, 1},
		{"csrf absent", "ADMIN", "", true, 403, 0},
		{"individual", "USER", "VALID_CSRF", true, 403, 0},
		{"company", "USER", "VALID_CSRF", true, 403, 0},
		{"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0},
		{"anonymous", "", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			canceller := &adminOrderCancellerDouble{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: test.role}}
			config := auth.CookieConfig{LocalHTTP: true}
			handler := orders.NewHandler(nil).WithAdminOrderCancellation(canceller)
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), handler, auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config))
			request := httptest.NewRequest(http.MethodPost, "/admin/orders/42/cancel", strings.NewReader(`{"expected_updated_at":"2026-09-07T10:00:00Z"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || canceller.calls != test.calls {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, canceller.calls, response.Body.String())
			}
		})
	}
}
