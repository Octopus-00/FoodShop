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
	"foodshop/api/internal/dashboard"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/stock"
	"foodshop/api/internal/subcategories"
)

type dashboardProviderStub struct{ calls int }

type stockReaderStub struct{ calls int }

func (reader *stockReaderStub) ListMovements(context.Context, stock.MovementQuery) (stock.MovementPage, error) {
	reader.calls++
	return stock.MovementPage{Items: []stock.Movement{}, Page: 1, Limit: 40}, nil
}

type stockAdjusterStub struct{ calls int }

type stockAdjustmentRepositoryStub struct{ calls int }

func (repository *stockAdjustmentRepositoryStub) Adjust(context.Context, stock.AdjustmentCommand) (stock.Item, error) {
	repository.calls++
	return stock.Item{}, nil
}

func (adjuster *stockAdjusterStub) AdjustStock(_ context.Context, adminID, productID int64, quantity string, expected *string, movementType string) (stock.Item, error) {
	adjuster.calls++
	if adminID != 1 || productID != 7 || quantity != "2.500" || expected == nil || *expected != "1.000" || movementType != stock.MovementAdjustment {
		panic("unexpected adjustment")
	}
	value := "2.500"
	return stock.Item{ProductID: 7, Quantity: &value, MinimumStock: "1.000", Critical: false}, nil
}

func (reader *stockReaderStub) List(context.Context, stock.Query) (stock.Page, error) {
	reader.calls++
	return stock.Page{Items: []stock.Item{}, Page: 1, Limit: 40}, nil
}

func (provider *dashboardProviderStub) Get(context.Context) (dashboard.Dashboard, error) {
	provider.calls++
	return dashboard.Dashboard{}, nil
}

func TestStockRouteRequiresAdmin(t *testing.T) {
	for _, test := range []struct {
		name, role    string
		cookie        bool
		status, calls int
	}{{"admin", "ADMIN", true, 200, 1}, {"individual", "USER", true, 403, 0}, {"company", "USER", true, 403, 0}, {"employee", "EMPLOYEE", true, 403, 0}, {"anonymous", "", false, 401, 0}} {
		t.Run(test.name, func(t *testing.T) {
			reader := &stockReaderStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cookie := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}), auth.RequireAuthentication(session, cookie), auth.RequireMutationAuthentication(session, cookie), AdminHandlers{Stock: stock.NewHandler(reader)})
			req := httptest.NewRequest(http.MethodGet, "/admin/stock", nil)
			if test.cookie {
				req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != test.status || reader.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", w.Code, reader.calls)
			}
		})
	}
}

func TestStockMovementRouteRequiresAdmin(t *testing.T) {
	for _, test := range []struct {
		name, role    string
		cookie        bool
		status, calls int
	}{{"admin", "ADMIN", true, 200, 1}, {"individual", "USER", true, 403, 0}, {"company", "USER", true, 403, 0}, {"employee", "EMPLOYEE", true, 403, 0}, {"anonymous", "", false, 401, 0}} {
		t.Run(test.name, func(t *testing.T) {
			reader := &stockReaderStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cookie := auth.CookieConfig{LocalHTTP: true}
			handler := stock.NewHandler(reader).WithMovementReader(reader)
			router := NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}), auth.RequireAuthentication(session, cookie), auth.RequireMutationAuthentication(session, cookie), AdminHandlers{Stock: handler})
			req := httptest.NewRequest(http.MethodGet, "/admin/stock/movements", nil)
			if test.cookie {
				req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != test.status || reader.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", w.Code, reader.calls)
			}
		})
	}
}

func TestDashboardRouteRequiresAdmin(t *testing.T) {
	for _, test := range []struct {
		name, role    string
		cookie        bool
		status, calls int
	}{{"admin", "ADMIN", true, 200, 1}, {"individual", "USER", true, 403, 0}, {"company", "USER", true, 403, 0}, {"employee", "EMPLOYEE", true, 403, 0}, {"anonymous", "", false, 401, 0}} {
		t.Run(test.name, func(t *testing.T) {
			provider := &dashboardProviderStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: "INDIVIDUAL"}}
			cookie := auth.CookieConfig{LocalHTTP: true}
			handler := dashboard.NewHandler(provider)
			router := NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}), auth.RequireAuthentication(session, cookie), auth.RequireMutationAuthentication(session, cookie), AdminHandlers{Dashboard: handler})
			req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
			if test.cookie {
				req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != test.status || provider.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", w.Code, provider.calls)
			}
		})
	}
}

func TestStockAdjustmentRouteRequiresAdminAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{{"admin", "ADMIN", "VALID_CSRF", true, 200, 1}, {"missing csrf", "ADMIN", "", true, 403, 0}, {"individual", "USER", "VALID_CSRF", true, 403, 0}, {"company", "USER", "VALID_CSRF", true, 403, 0}, {"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0}, {"anonymous", "", "VALID_CSRF", false, 401, 0}} {
		t.Run(test.name, func(t *testing.T) {
			adjuster := &stockAdjusterStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role}}
			cookie := auth.CookieConfig{LocalHTTP: true}
			handler := stock.NewHandler(&stockReaderStub{}, adjuster)
			router := NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}), auth.RequireAuthentication(session, cookie), auth.RequireMutationAuthentication(session, cookie), AdminHandlers{Stock: handler})
			req := httptest.NewRequest(http.MethodPost, "/admin/stock/7/adjust", strings.NewReader(`{"quantity":"2.500","expected_quantity":"1.000","movement_type":"ADJUSTMENT"}`))
			req.Header.Set("Content-Type", "application/json")
			if test.csrf != "" {
				req.Header.Set("X-CSRF-Token", test.csrf)
			}
			if test.cookie {
				req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != test.status || adjuster.calls != test.calls {
				t.Fatalf("status/calls=%d/%d", w.Code, adjuster.calls)
			}
		})
	}
}

func TestStockAdjustmentRejectsManualSaleAndUnknownMovementType(t *testing.T) {
	for _, movementType := range []string{"SALE", "anything"} {
		t.Run(movementType, func(t *testing.T) {
			repository := &stockAdjustmentRepositoryStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "ADMIN"}}
			cookie := auth.CookieConfig{LocalHTTP: true}
			handler := stock.NewHandler(&stockReaderStub{}, stock.NewService(repository))
			router := NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(&orderProcessorDouble{}), auth.RequireAuthentication(session, cookie), auth.RequireMutationAuthentication(session, cookie), AdminHandlers{Stock: handler})
			body := `{"quantity":"2.500","expected_quantity":"1.000","movement_type":"` + movementType + `"}`
			req := httptest.NewRequest(http.MethodPost, "/admin/stock/7/adjust", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-CSRF-Token", "VALID_CSRF")
			req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusUnprocessableEntity || repository.calls != 0 || !strings.Contains(w.Body.String(), `"code":"invalid_movement_type"`) {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, repository.calls, w.Body.String())
			}
		})
	}
}
