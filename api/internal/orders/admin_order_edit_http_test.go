package orders

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
)

type adminEditHTTPDouble struct {
	operation string
	actorID   int64
	orderID   int64
	itemID    int64
	productID int64
	quantity  string
	expected  time.Time
	err       error
}

func (double *adminEditHTTPDouble) AddOrderItem(_ context.Context, actorID, orderID, productID int64, quantity string, expected time.Time) (OrderDetail, error) {
	double.operation, double.actorID, double.orderID, double.productID, double.quantity, double.expected = "add", actorID, orderID, productID, quantity, expected
	return emptyAdminEditDetail(orderID, expected), double.err
}
func (double *adminEditHTTPDouble) UpdateOrderItem(_ context.Context, actorID, orderID, itemID int64, quantity string, expected time.Time) (OrderDetail, error) {
	double.operation, double.actorID, double.orderID, double.itemID, double.quantity, double.expected = "update", actorID, orderID, itemID, quantity, expected
	return emptyAdminEditDetail(orderID, expected), double.err
}
func (double *adminEditHTTPDouble) RemoveOrderItem(_ context.Context, actorID, orderID, itemID int64, expected time.Time) (OrderDetail, error) {
	double.operation, double.actorID, double.orderID, double.itemID, double.expected = "remove", actorID, orderID, itemID, expected
	return emptyAdminEditDetail(orderID, expected), double.err
}

type adminEditSessionValidator struct{}

func (adminEditSessionValidator) ValidateWithCSRF(context.Context, string, string) (sessions.Identity, error) {
	return sessions.Identity{UserID: 91, Role: "ADMIN"}, nil
}

func TestAdminOrderEditHTTPExactRequests(t *testing.T) {
	for _, test := range []struct {
		name, method, target, body, operation string
		handler                               func(*Handler, http.ResponseWriter, *http.Request)
	}{
		{"add", http.MethodPost, "/admin/orders/42/items", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00.123456Z"}`, "add", (*Handler).AddAdminOrderItem},
		{"update", http.MethodPatch, "/admin/orders/42/items/8", `{"quantity":"5","expected_updated_at":"2026-09-07T10:00:00.123456Z"}`, "update", (*Handler).UpdateAdminOrderItem},
		{"remove", http.MethodDelete, "/admin/orders/42/items/8", `{"expected_updated_at":"2026-09-07T10:00:00.123456Z"}`, "remove", (*Handler).RemoveAdminOrderItem},
	} {
		t.Run(test.name, func(t *testing.T) {
			double := &adminEditHTTPDouble{}
			handler := NewHandler(nil).WithAdminOrderEditor(double)
			request := httptest.NewRequest(test.method, test.target, strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-CSRF-Token", "csrf")
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
			request.SetPathValue("id", "42")
			if test.operation != "add" {
				request.SetPathValue("itemID", "8")
			}
			response := httptest.NewRecorder()
			endpoint := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { test.handler(handler, w, r) })
			auth.RequireMutationAuthentication(adminEditSessionValidator{}, auth.CookieConfig{LocalHTTP: true})(auth.RequireAdmin(endpoint)).ServeHTTP(response, request)
			if response.Code != http.StatusOK || double.operation != test.operation || double.actorID != 91 || double.orderID != 42 || double.expected.Nanosecond() != 123456000 {
				t.Fatalf("response=%d operation=%s values=%+v body=%s", response.Code, double.operation, double, response.Body.String())
			}
			if test.operation == "add" && (double.productID != 70 || double.quantity != "3") {
				t.Fatalf("add=%+v", double)
			}
			if test.operation == "update" && (double.itemID != 8 || double.quantity != "5") {
				t.Fatalf("update=%+v", double)
			}
		})
	}
}

func TestAdminOrderEditHTTPStrictProtocolAndErrors(t *testing.T) {
	for _, test := range []struct {
		name, contentType, body string
		err                     error
		status                  int
		code                    string
	}{
		{"content type", "text/plain", `{}`, nil, 415, "unsupported_media_type"},
		{"unknown", "application/json", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z","price":1}`, nil, 400, "invalid_request"},
		{"duplicate", "application/json", `{"product_id":"70","product_id":"71","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`, nil, 400, "invalid_request"},
		{"multiple", "application/json", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}{}`, nil, 400, "invalid_request"},
		{"stale", "application/json", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`, ErrStaleOrder, 409, "stale_order"},
		{"inactive", "application/json", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`, ErrProductInactive, 409, "product_unavailable"},
		{"last", "application/json", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`, ErrLastOrderItem, 422, "last_item"},
		{"quantity", "application/json", `{"product_id":"70","quantity":"0","expected_updated_at":"2026-09-07T10:00:00Z"}`, ErrNonPositiveQuantity, 422, "invalid_quantity"},
		{"internal private", "application/json", `{"product_id":"70","quantity":"3","expected_updated_at":"2026-09-07T10:00:00Z"}`, errors.New("SENSITIVE SQL"), 500, "internal_error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			double := &adminEditHTTPDouble{err: test.err}
			handler := NewHandler(nil).WithAdminOrderEditor(double)
			request := httptest.NewRequest(http.MethodPost, "/admin/orders/42/items", strings.NewReader(test.body))
			request.SetPathValue("id", "42")
			request.Header.Set("Content-Type", test.contentType)
			request = request.WithContext(context.WithValue(request.Context(), testIdentityContextKey{}, true))
			response := httptest.NewRecorder()
			// Le middleware est volontairement traversé pour déposer une véritable Identity.
			request.Header.Set("X-CSRF-Token", "csrf")
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
			auth.RequireMutationAuthentication(adminEditSessionValidator{}, auth.CookieConfig{LocalHTTP: true})(auth.RequireAdmin(http.HandlerFunc(handler.AddAdminOrderItem))).ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || strings.Contains(response.Body.String(), "SENSITIVE") {
				t.Fatalf("response=%d %s", response.Code, response.Body.String())
			}
		})
	}
}

type testIdentityContextKey struct{}

func emptyAdminEditDetail(orderID int64, updatedAt time.Time) OrderDetail {
	kind := OrderCustomerTypeIndividual
	return OrderDetail{Order: Order{ID: orderID, CustomerUserID: 1, CreatedByUserID: 1, CustomerType: &kind, Status: OrderStatusPending, UpdatedAt: updatedAt}}
}
