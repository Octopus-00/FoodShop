package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"foodshop/api/internal/orders"
	"foodshop/api/internal/sessions"
)

func TestRouterCheckoutSecurityRunsBeforeRequestParsing(t *testing.T) {
	processor := &orderProcessorDouble{}
	validator := &categorySessionDouble{}
	body := &checkoutUnreadBody{}
	request := httptest.NewRequest(http.MethodPost, "/orders/checkout", nil)
	request.Body = body
	request.Header["Content-Type"] = []string{"broken", "application/xml"}
	request.Header["Idempotency-Key"] = []string{"first", "second"}
	recorder := httptest.NewRecorder()
	newOrdersRouter(processor, validator).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized || body.read || processor.calls != 0 || validator.csrfCalls != 0 {
		t.Fatalf("status=%d bodyRead=%v processor=%d csrf=%d", recorder.Code, body.read, processor.calls, validator.csrfCalls)
	}
}

type checkoutUnreadBody struct{ read bool }

func (body *checkoutUnreadBody) Read([]byte) (int, error) {
	body.read = true
	return 0, io.EOF
}

func (*checkoutUnreadBody) Close() error { return nil }

func TestRouterCheckoutAdversarialSessionsAndCSRF(t *testing.T) {
	tests := []struct {
		name         string
		cookieName   string
		csrfValues   []string
		sessionError error
		status       int
		serviceCalls int
	}{
		{name: "unknown_cookie", cookieName: "other_cookie", csrfValues: []string{"VALID_CSRF"}, status: 401},
		{name: "expired_or_revoked_session", cookieName: "foodshop_session", csrfValues: []string{"VALID_CSRF"}, sessionError: sessions.ErrInvalidSession, status: 401},
		{name: "csrf_absent", cookieName: "foodshop_session", status: 403},
		{name: "csrf_empty", cookieName: "foodshop_session", csrfValues: []string{""}, status: 403},
		{name: "csrf_invalid", cookieName: "foodshop_session", csrfValues: []string{"WRONG"}, status: 403},
		{name: "csrf_duplicate", cookieName: "foodshop_session", csrfValues: []string{"VALID_CSRF", "VALID_CSRF"}, status: 403},
		{name: "valid", cookieName: "foodshop_session", csrfValues: []string{"VALID_CSRF"}, status: 200, serviceCalls: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			processor := &orderProcessorDouble{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, sessionErr: test.sessionError}
			request := checkoutRouterRequest(http.MethodPost, false, "")
			if test.cookieName != "" {
				request.AddCookie(&http.Cookie{Name: test.cookieName, Value: "SESSION"})
			}
			for _, csrf := range test.csrfValues {
				request.Header.Add("X-CSRF-Token", csrf)
			}
			recorder := httptest.NewRecorder()
			newOrdersRouter(processor, validator).ServeHTTP(recorder, request)
			if recorder.Code != test.status || processor.calls != test.serviceCalls {
				t.Fatalf("status=%d processor=%d", recorder.Code, processor.calls)
			}
		})
	}
}

func TestRouterCheckoutPassesEveryIdentityShape(t *testing.T) {
	identities := []sessions.Identity{
		{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"},
		{UserID: 2, Role: "USER", CustomerType: "COMPANY"},
		{UserID: 3, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"},
		{UserID: 4, Role: "UNKNOWN", CustomerType: "UNKNOWN"},
	}
	for _, identity := range identities {
		t.Run(identity.Role+identity.CustomerType, func(t *testing.T) {
			processor := &orderProcessorDouble{}
			validator := &categorySessionDouble{identity: identity}
			recorder := httptest.NewRecorder()
			newOrdersRouter(processor, validator).ServeHTTP(recorder, checkoutRouterRequest(http.MethodPost, true, "VALID_CSRF"))
			want := orders.CheckoutIdentity{UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType}
			if recorder.Code != http.StatusOK || processor.calls != 1 || processor.identity != want {
				t.Fatalf("status=%d calls=%d identity=%#v", recorder.Code, processor.calls, processor.identity)
			}
		})
	}
}

func TestRouterCheckoutOptionsAndPathCleaning(t *testing.T) {
	tests := []struct {
		name, method, path string
		status             int
		allow              string
		location           string
	}{
		{name: "options", method: http.MethodOptions, path: "/orders/checkout", status: http.StatusMethodNotAllowed, allow: "GET, HEAD, POST"},
		{name: "trailing_slash", method: http.MethodPost, path: "/orders/checkout/", status: http.StatusNotFound},
		{name: "double_slash", method: http.MethodPost, path: "/orders//checkout", status: http.StatusMovedPermanently, location: "/orders/checkout"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			processor := &orderProcessorDouble{}
			validator := &categorySessionDouble{}
			recorder := httptest.NewRecorder()
			newOrdersRouter(processor, validator).ServeHTTP(recorder, httptest.NewRequest(test.method, test.path, nil).WithContext(context.Background()))
			if recorder.Code != test.status || recorder.Header().Get("Allow") != test.allow || recorder.Header().Get("Location") != test.location {
				t.Fatalf("status=%d Allow=%q Location=%q", recorder.Code, recorder.Header().Get("Allow"), recorder.Header().Get("Location"))
			}
			if processor.calls != 0 || validator.csrfCalls != 0 {
				t.Fatal("middleware or handler unexpectedly reached")
			}
		})
	}
}
