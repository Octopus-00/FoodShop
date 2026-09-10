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

type packagingLedgerStub struct{ balanceCalls, historyCalls, createCalls int }

func (stub *packagingLedgerStub) Balance(context.Context, int64) ([]packaging.BalanceItem, error) {
	stub.balanceCalls++
	return []packaging.BalanceItem{}, nil
}
func (stub *packagingLedgerStub) History(context.Context, int64) ([]packaging.Movement, error) {
	stub.historyCalls++
	return []packaging.Movement{}, nil
}
func (stub *packagingLedgerStub) Create(context.Context, int64, int64, packaging.CreateMovementInput) (packaging.CreateMovementResult, error) {
	stub.createCalls++
	now := time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC)
	return packaging.CreateMovementResult{Movement: packaging.Movement{ID: 1, PackagingTypeID: 1, PackagingTypeName: "G1", MovementType: packaging.MovementReturn, QuantityDelta: "-5", OccurredAt: now, CreatedByUserID: 9, CreatedAt: now}, Balance: "-5"}, nil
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

func TestPackagingLedgerReadRoutesRequireAdminWithoutCSRF(t *testing.T) {
	for _, path := range []string{"/admin/companies/42/packaging-balance", "/admin/companies/42/packaging-movements"} {
		for _, test := range []struct {
			name, role string
			cookie     bool
			status     int
		}{
			{"admin", "ADMIN", true, 200}, {"individual", "USER", true, 403}, {"employee", "EMPLOYEE", true, 403}, {"anonymous", "", false, 401},
		} {
			t.Run(path+"/"+test.name, func(t *testing.T) {
				ledger := &packagingLedgerStub{}
				session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: test.role}}
				config := auth.CookieConfig{LocalHTTP: true}
				handler := packaging.NewHandler(&packagingListerStub{}).WithLedger(ledger)
				router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config), ApplicationHandlers{Packaging: handler})
				request := httptest.NewRequest(http.MethodGet, path, nil)
				if test.cookie {
					request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				calls := ledger.balanceCalls + ledger.historyCalls
				expectedCalls := 0
				if test.status == 200 {
					expectedCalls = 1
				}
				if response.Code != test.status || calls != expectedCalls || session.csrfCalls != 0 {
					t.Fatalf("status/calls/csrf=%d/%d/%d body=%s", response.Code, calls, session.csrfCalls, response.Body.String())
				}
			})
		}
	}
}

func TestPackagingMovementMutationRequiresAdminAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{
		{"admin", "ADMIN", "VALID_CSRF", true, 201, 1}, {"csrf absent", "ADMIN", "", true, 403, 0},
		{"individual", "USER", "VALID_CSRF", true, 403, 0}, {"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0}, {"anonymous", "", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := &packagingLedgerStub{}
			session := &categorySessionDouble{identity: sessions.Identity{UserID: 9, Role: test.role}}
			config := auth.CookieConfig{LocalHTTP: true}
			handler := packaging.NewHandler(&packagingListerStub{}).WithLedger(ledger)
			router := NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(session, config), auth.RequireMutationAuthentication(session, config), ApplicationHandlers{Packaging: handler})
			request := httptest.NewRequest(http.MethodPost, "/admin/companies/42/packaging-movements", strings.NewReader(`{"packaging_type_id":"1","movement_type":"RETURN","quantity":5,"occurred_at":"2026-09-10T08:00:00Z","reason":"Retour"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || ledger.createCalls != test.calls {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, ledger.createCalls, response.Body.String())
			}
		})
	}
}
