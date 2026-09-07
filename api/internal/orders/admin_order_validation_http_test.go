package orders

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
)

type adminValidatorFunc func(context.Context, int64, int64) error

type validationSessionStub struct{ identity sessions.Identity }

func (stub validationSessionStub) Validate(context.Context, string) (sessions.Identity, error) {
	return stub.identity, nil
}

func withValidationIdentity(handler http.Handler, identity sessions.Identity) http.Handler {
	return auth.RequireAuthentication(validationSessionStub{identity: identity}, auth.CookieConfig{LocalHTTP: true})(handler)
}

func (function adminValidatorFunc) ValidateOrder(ctx context.Context, actorID, orderID int64) error {
	return function(ctx, actorID, orderID)
}

func TestValidateAdminOrderHTTPContract(t *testing.T) {
	called := 0
	handler := NewAdminHandler(nil, nil, adminValidatorFunc(func(_ context.Context, actorID, orderID int64) error {
		called++
		if actorID != 19 || orderID != 42 {
			t.Fatalf("ids=%d/%d", actorID, orderID)
		}
		return nil
	}))
	req := httptest.NewRequest(http.MethodPost, "/admin/orders/42/validate", nil)
	req.SetPathValue("id", "42")
	req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
	w := httptest.NewRecorder()
	withValidationIdentity(http.HandlerFunc(handler.ValidateAdminOrder), sessions.Identity{UserID: 19, Role: "ADMIN"}).ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 || called != 1 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response=%d %q calls=%d", w.Code, w.Body.String(), called)
	}
}

func TestValidateAdminOrderHTTPFailures(t *testing.T) {
	tests := []struct {
		name, id, body string
		failure        error
		status         int
		code           string
	}{
		{"invalid id", "01", "", nil, 400, "invalid_request"},
		{"body", "42", `{}`, nil, 400, "invalid_request"},
		{"not found", "42", "", ErrOrderNotFound, 404, "not_found"},
		{"stock", "42", "", ErrInsufficientStock, 409, "insufficient_stock"},
		{"missing stock", "42", "", ErrStockNotFound, 409, "insufficient_stock"},
		{"inactive product", "42", "", ErrProductInactive, 409, "product_unavailable"},
		{"missing product", "42", "", ErrProductNotFound, 409, "product_unavailable"},
		{"minimum", "42", "", ErrMinimumOrderAmount, 422, "minimum_order_amount"},
		{"transition", "42", "", ErrInvalidOrderTransition, 409, "invalid_transition"},
		{"private", "42", "", errors.New("SENSITIVE SQL"), 500, "internal_error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			h := NewAdminHandler(nil, nil, adminValidatorFunc(func(context.Context, int64, int64) error { calls++; return test.failure }))
			req := httptest.NewRequest(http.MethodPost, "/admin/orders/"+test.id+"/validate", strings.NewReader(test.body))
			req.SetPathValue("id", test.id)
			req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
			w := httptest.NewRecorder()
			withValidationIdentity(http.HandlerFunc(h.ValidateAdminOrder), sessions.Identity{UserID: 1, Role: "ADMIN"}).ServeHTTP(w, req)
			if w.Code != test.status || !strings.Contains(w.Body.String(), test.code) || strings.Contains(w.Body.String(), "SENSITIVE") {
				t.Fatalf("response=%d %s", w.Code, w.Body.String())
			}
			if (test.name == "invalid id" || test.name == "body") && calls != 0 {
				t.Fatal("service called")
			}
		})
	}
}
