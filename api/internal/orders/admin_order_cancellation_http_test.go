package orders

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/sessions"
)

type adminOrderCancellerFunc func(context.Context, int64, int64, time.Time) error

func (function adminOrderCancellerFunc) CancelOrder(ctx context.Context, actorID, orderID int64, expected time.Time) error {
	return function(ctx, actorID, orderID, expected)
}

func TestCancelAdminOrderHTTPContract(t *testing.T) {
	calls := 0
	handler := NewHandler(nil).WithAdminOrderCancellation(adminOrderCancellerFunc(func(_ context.Context, actorID, orderID int64, expected time.Time) error {
		calls++
		if actorID != 19 || orderID != 42 || expected.Format(time.RFC3339Nano) != "2026-09-07T10:00:00.123456Z" {
			t.Fatalf("arguments=%d/%d/%s", actorID, orderID, expected)
		}
		return nil
	}))
	req := httptest.NewRequest(http.MethodPost, "/admin/orders/42/cancel", strings.NewReader(`{"expected_updated_at":"2026-09-07T10:00:00.123456Z"}`))
	req.SetPathValue("id", "42")
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
	w := httptest.NewRecorder()
	withValidationIdentity(http.HandlerFunc(handler.CancelAdminOrder), sessions.Identity{UserID: 19, Role: "ADMIN"}).ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 || calls != 1 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response=%d %q calls=%d", w.Code, w.Body.String(), calls)
	}
}

func TestCancelAdminOrderHTTPFailures(t *testing.T) {
	tests := []struct {
		name, id, body, contentType string
		failure                     error
		status                      int
		code                        string
	}{
		{"leading zero id", "01", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", nil, 400, "invalid_request"},
		{"zero id", "0", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", nil, 400, "invalid_request"},
		{"negative id", "-1", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", nil, 400, "invalid_request"},
		{"text id", "abc", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", nil, 400, "invalid_request"},
		{"overflow id", "9223372036854775808", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", nil, 400, "invalid_request"},
		{"missing version", "42", `{}`, "application/json", nil, 400, "invalid_request"},
		{"wrong type", "42", `{"expected_updated_at":1}`, "application/json", nil, 400, "invalid_request"},
		{"unknown field", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z","reason":"x"}`, "application/json", nil, 400, "invalid_request"},
		{"duplicate field", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z","expected_updated_at":"2026-09-07T10:00:01Z"}`, "application/json", nil, 400, "invalid_request"},
		{"multiple documents", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}{}`, "application/json", nil, 400, "invalid_request"},
		{"wrong media", "42", `{}`, "text/plain", nil, 415, "unsupported_media_type"},
		{"not found", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", ErrOrderNotFound, 404, "not_found"},
		{"stale", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", ErrStaleOrder, 409, "stale_order"},
		{"already cancelled", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", ErrOrderAlreadyCancelled, 409, "already_cancelled"},
		{"payment", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", ErrCancellationPaymentState, 409, "payment_incompatible"},
		{"state", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", ErrInvalidOrderTransition, 409, "invalid_state"},
		{"private", "42", `{"expected_updated_at":"2026-09-07T10:00:00Z"}`, "application/json", errors.New("SENSITIVE SQL"), 500, "internal_error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			handler := NewHandler(nil).WithAdminOrderCancellation(adminOrderCancellerFunc(func(context.Context, int64, int64, time.Time) error {
				calls++
				return test.failure
			}))
			req := httptest.NewRequest(http.MethodPost, "/admin/orders/"+test.id+"/cancel", strings.NewReader(test.body))
			req.SetPathValue("id", test.id)
			if test.contentType != "" {
				req.Header.Set("Content-Type", test.contentType)
			}
			req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
			w := httptest.NewRecorder()
			withValidationIdentity(http.HandlerFunc(handler.CancelAdminOrder), sessions.Identity{UserID: 1, Role: "ADMIN"}).ServeHTTP(w, req)
			if w.Code != test.status || !strings.Contains(w.Body.String(), test.code) || strings.Contains(w.Body.String(), "SENSITIVE") {
				t.Fatalf("response=%d %s", w.Code, w.Body.String())
			}
			if test.failure == nil && calls != 0 {
				t.Fatal("service appelé sur requête invalide")
			}
		})
	}
}

func TestCancelAdminOrderRejectsOversizedBody(t *testing.T) {
	calls := 0
	handler := NewHandler(nil).WithAdminOrderCancellation(adminOrderCancellerFunc(func(context.Context, int64, int64, time.Time) error {
		calls++
		return nil
	}))
	req := httptest.NewRequest(http.MethodPost, "/admin/orders/42/cancel", strings.NewReader(`{}`+strings.Repeat(" ", maxCheckoutBody)))
	req.SetPathValue("id", "42")
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "session"})
	w := httptest.NewRecorder()
	withValidationIdentity(http.HandlerFunc(handler.CancelAdminOrder), sessions.Identity{UserID: 1, Role: "ADMIN"}).ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "payload_too_large") || calls != 0 {
		t.Fatalf("response=%d %s calls=%d", w.Code, w.Body.String(), calls)
	}
}
