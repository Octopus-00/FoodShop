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
	"foodshop/api/internal/claims"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type claimsRouterServiceStub struct{ createCalls, listCalls, getCalls, acceptCalls, refuseCalls, prepareCalls, deliverCalls int }

func (stub *claimsRouterServiceStub) CreateClaim(context.Context, claims.CreateClaimCommand) (claims.Claim, error) {
	stub.createCalls++
	quantity, _ := orders.ParseQuantity("1")
	now := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	return claims.Claim{ID: 1, OrderID: 2, OrderItemID: 3, Reason: claims.ClaimReasonMissingProduct, Status: claims.ClaimStatusOpen, ClaimedQuantity: quantity, CreatedByAdminUserID: 9, CreatedAt: now, UpdatedAt: now}, nil
}
func (stub *claimsRouterServiceStub) ListClaims(context.Context, claims.ClaimFilter) (claims.ClaimPage, error) {
	stub.listCalls++
	return claims.ClaimPage{Items: []claims.ClaimSummary{}, Page: 1, Limit: 40}, nil
}
func (stub *claimsRouterServiceStub) GetClaim(context.Context, int64) (claims.ClaimDetail, error) {
	stub.getCalls++
	quantity, _ := orders.ParseQuantity("1")
	price, _ := orders.NewUnitPriceCents(100)
	vat, _ := orders.ParseVATRate("8.10")
	now := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	summary := claims.ClaimSummary{Claim: claims.Claim{ID: 1, OrderID: 2, OrderItemID: 3, Reason: claims.ClaimReasonMissingProduct, Status: claims.ClaimStatusOpen, ClaimedQuantity: quantity, CreatedByAdminUserID: 9, CreatedAt: now, UpdatedAt: now}, OrderNumber: "FS-1", CustomerUserID: 4, CreatedByUserID: 4, ProductReference: "P1", ProductName: "P", ProductUnit: "PIECE", OrderedQuantity: quantity}
	return claims.ClaimDetail{Summary: summary, Item: claims.ClaimOrderItemSnapshot{ProductReference: "P1", ProductName: "P", ProductUnit: "PIECE", OrderedQuantity: quantity, UnitPriceCents: price, VATRate: vat, LineHTExactCents: "100.000", LineTotalCents: "100"}, Events: []claims.ClaimEvent{}}, nil
}
func (stub *claimsRouterServiceStub) AcceptClaim(context.Context, claims.AcceptClaimCommand) (claims.ClaimDetail, error) {
	stub.acceptCalls++
	return claimsRouterDetail(claims.ClaimStatusAccepted, claims.ClaimOutcomeCreditNote), nil
}
func (stub *claimsRouterServiceStub) RefuseClaim(context.Context, claims.RefuseClaimCommand) (claims.ClaimDetail, error) {
	stub.refuseCalls++
	return claimsRouterDetail(claims.ClaimStatusRefused, ""), nil
}
func (stub *claimsRouterServiceStub) PrepareReplacement(context.Context, claims.PrepareReplacementCommand) (claims.ClaimDetail, error) {
	stub.prepareCalls++
	return claimsRouterDetail(claims.ClaimStatusAccepted, claims.ClaimOutcomeReplacement), nil
}
func (stub *claimsRouterServiceStub) DeliverReplacement(context.Context, claims.DeliverReplacementCommand) (claims.ClaimDetail, error) {
	stub.deliverCalls++
	return claimsRouterDetail(claims.ClaimStatusAccepted, claims.ClaimOutcomeReplacement), nil
}

func claimsRouterDetail(status claims.ClaimStatus, outcomeType claims.ClaimOutcomeType) claims.ClaimDetail {
	quantity, _ := orders.ParseQuantity("1")
	now := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	adminID := int64(9)
	claim := claims.Claim{ID: 1, OrderID: 2, OrderItemID: 3, Reason: claims.ClaimReasonMissingProduct,
		Status: status, ClaimedQuantity: quantity, CreatedByAdminUserID: adminID, CreatedAt: now, UpdatedAt: now}
	if status != claims.ClaimStatusOpen {
		claim.ResolvedAt, claim.ResolvedByAdminUserID = &now, &adminID
	}
	detail := claims.ClaimDetail{Summary: claims.ClaimSummary{Claim: claim}}
	if outcomeType != "" {
		detail.Outcome = &claims.ClaimOutcome{ID: 4, ClaimID: 1, OutcomeType: outcomeType, CreatedAt: now, CreatedByAdminUserID: adminID}
	}
	return detail
}

type claimsRouterValidator struct{ identity sessions.Identity }

func (validator claimsRouterValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return validator.identity, nil
}
func (validator claimsRouterValidator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return validator.identity, nil
}

func TestAdminClaimsReadRoutesRequireAdminSession(t *testing.T) {
	for _, path := range []string{"/admin/claims", "/admin/claims/1"} {
		for _, test := range []struct {
			name, role string
			cookie     bool
			status     int
			calls      int
		}{
			{"admin", "ADMIN", true, 200, 1},
			{"user", "USER", true, 403, 0},
			{"employee", "EMPLOYEE", true, 403, 0},
			{"anonymous", "", false, 401, 0},
		} {
			t.Run(path+"/"+test.name, func(t *testing.T) {
				service := &claimsRouterServiceStub{}
				router := newClaimsRouter(service, claimsRouterValidator{sessions.Identity{UserID: 9, Role: test.role}})
				request := httptest.NewRequest(http.MethodGet, path, nil)
				if test.cookie {
					request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				calls := service.listCalls + service.getCalls
				if response.Code != test.status || calls != test.calls {
					t.Fatalf("status/calls=%d/%d body=%s", response.Code, calls, response.Body.String())
				}
			})
		}
	}
}

func TestAdminClaimsCreateRequiresAdminSessionAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, csrf string
		cookie           bool
		status, calls    int
	}{
		{"admin", "ADMIN", "VALID_CSRF", true, 201, 1},
		{"admin without csrf", "ADMIN", "", true, 403, 0},
		{"user", "USER", "VALID_CSRF", true, 403, 0},
		{"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0},
		{"anonymous", "", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &claimsRouterServiceStub{}
			router := newClaimsRouter(service, claimsRouterValidator{sessions.Identity{UserID: 9, Role: test.role}})
			request := httptest.NewRequest(http.MethodPost, "/admin/claims", strings.NewReader(`{"order_id":"2","order_item_id":"3","claimed_quantity":"1","reason":"MISSING_PRODUCT"}`))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || service.createCalls != test.calls {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, service.createCalls, response.Body.String())
			}
		})
	}
}

func TestAdminClaimsDecisionRoutesRequireAdminSessionAndCSRF(t *testing.T) {
	for _, endpoint := range []string{"accept", "refuse"} {
		for _, test := range []struct {
			name, role, csrf string
			cookie           bool
			status, calls    int
		}{
			{"admin", "ADMIN", "VALID_CSRF", true, 200, 1},
			{"admin without csrf", "ADMIN", "", true, 403, 0},
			{"user", "USER", "VALID_CSRF", true, 403, 0},
			{"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0},
			{"anonymous", "", "", false, 401, 0},
		} {
			t.Run(endpoint+"/"+test.name, func(t *testing.T) {
				service := &claimsRouterServiceStub{}
				router := newClaimsRouter(service, claimsRouterValidator{sessions.Identity{UserID: 9, Role: test.role}})
				body := `{}`
				if endpoint == "accept" {
					body = `{"outcome":{"type":"CREDIT_NOTE"}}`
				}
				request := httptest.NewRequest(http.MethodPost, "/admin/claims/1/"+endpoint, strings.NewReader(body))
				request.Header.Set("Content-Type", "application/json")
				if test.cookie {
					request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
				}
				if test.csrf != "" {
					request.Header.Set("X-CSRF-Token", test.csrf)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				calls := service.acceptCalls + service.refuseCalls
				if response.Code != test.status || calls != test.calls {
					t.Fatalf("status/calls=%d/%d body=%s", response.Code, calls, response.Body.String())
				}
			})
		}
	}
}

func TestAdminReplacementRoutesRequireAdminSessionAndCSRF(t *testing.T) {
	for _, endpoint := range []string{"prepare", "deliver"} {
		for _, test := range []struct {
			name, role, csrf string
			cookie           bool
			status, calls    int
		}{
			{"admin", "ADMIN", "VALID_CSRF", true, 200, 1},
			{"admin without csrf", "ADMIN", "", true, 403, 0},
			{"user", "USER", "VALID_CSRF", true, 403, 0},
			{"employee", "EMPLOYEE", "VALID_CSRF", true, 403, 0},
			{"anonymous", "", "", false, 401, 0},
		} {
			t.Run(endpoint+"/"+test.name, func(t *testing.T) {
				service := &claimsRouterServiceStub{}
				router := newClaimsRouter(service, claimsRouterValidator{sessions.Identity{UserID: 9, Role: test.role}})
				request := httptest.NewRequest(http.MethodPost, "/admin/replacements/1/"+endpoint, strings.NewReader(`{}`))
				request.Header.Set("Content-Type", "application/json")
				if test.cookie {
					request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
				}
				if test.csrf != "" {
					request.Header.Set("X-CSRF-Token", test.csrf)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				calls := service.prepareCalls + service.deliverCalls
				if response.Code != test.status || calls != test.calls {
					t.Fatalf("status/calls=%d/%d body=%s", response.Code, calls, response.Body.String())
				}
			})
		}
	}
}

func TestAdminClaimsRoutesMethodMatrix(t *testing.T) {
	service := &claimsRouterServiceStub{}
	router := newClaimsRouter(service, claimsRouterValidator{sessions.Identity{UserID: 9, Role: "ADMIN"}})
	for _, test := range []struct{ method, path, allow string }{
		{http.MethodPut, "/admin/claims", "GET, HEAD, POST"},
		{http.MethodDelete, "/admin/claims/1", "GET, HEAD"},
		{http.MethodGet, "/admin/claims/1/accept", "POST"},
		{http.MethodDelete, "/admin/claims/1/refuse", "POST"},
		{http.MethodGet, "/admin/replacements/1/prepare", "POST"},
		{http.MethodPut, "/admin/replacements/1/prepare", "POST"},
		{http.MethodPatch, "/admin/replacements/1/prepare", "POST"},
		{http.MethodDelete, "/admin/replacements/1/prepare", "POST"},
		{http.MethodGet, "/admin/replacements/1/deliver", "POST"},
		{http.MethodPut, "/admin/replacements/1/deliver", "POST"},
		{http.MethodPatch, "/admin/replacements/1/deliver", "POST"},
		{http.MethodDelete, "/admin/replacements/1/deliver", "POST"},
	} {
		request := httptest.NewRequest(test.method, test.path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != test.allow {
			t.Fatalf("%s %s status/allow=%d/%q", test.method, test.path, response.Code, response.Header().Get("Allow"))
		}
	}
	if service.createCalls+service.listCalls+service.getCalls+service.acceptCalls+service.refuseCalls+service.prepareCalls+service.deliverCalls != 0 {
		t.Fatal("a refused method reached the Claims handler")
	}
}

func newClaimsRouter(service claims.AdminClaimService, validator claimsRouterValidator) http.Handler {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(
		auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
		auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config),
		ApplicationHandlers{Claims: claims.NewHandler(service)},
	)
}
