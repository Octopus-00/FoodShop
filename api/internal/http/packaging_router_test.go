package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/packaging"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type packagingListerStub struct{ calls int }

func (stub *packagingListerStub) ListActive(context.Context) ([]packaging.Type, error) {
	stub.calls++
	return []packaging.Type{{ID: 1, Name: "IFCO LL", UnitValueCents: 320, Active: true, SortOrder: 1}}, nil
}

func TestPackagingTypesRouteRequiresAdmin(t *testing.T) {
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
			lister := &packagingListerStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: test.role}}
			config := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config), ApplicationHandlers{Packaging: packaging.NewHandler(lister)})
			request := httptest.NewRequest(http.MethodGet, "/admin/packaging-types", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || lister.calls != test.calls {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, lister.calls, response.Body.String())
			}
		})
	}
}
