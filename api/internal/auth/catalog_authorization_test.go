package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/sessions"
)

type catalogValidator func(context.Context, string) (sessions.Identity, error)

func (v catalogValidator) Validate(ctx context.Context, token string) (sessions.Identity, error) {
	return v(ctx, token)
}

func TestRequireShopCustomerProfiles(t *testing.T) {
	tests := []struct {
		name, role, customerType string
		status                   int
		called                   bool
	}{
		{"individual", "USER", "INDIVIDUAL", 204, true},
		{"company", "USER", "COMPANY", 204, true},
		{"employee", "EMPLOYEE", "INDIVIDUAL", 403, false},
		{"admin_individual", "ADMIN", "INDIVIDUAL", 403, false},
		{"unknown_customer", "USER", "UNKNOWN", 403, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			})
			validator := catalogValidator(func(context.Context, string) (sessions.Identity, error) {
				return sessions.Identity{UserID: 1, Role: test.role, CustomerType: test.customerType}, nil
			})
			handler := RequireAuthentication(validator, CookieConfig{LocalHTTP: true})(RequireShopCustomer(next))
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status || called != test.called {
				t.Fatalf("status/called=%d/%v", response.Code, called)
			}
			if test.status == 403 && (!strings.Contains(response.Body.String(), `"code":"forbidden"`) || response.Header().Get("Cache-Control") != "no-store") {
				t.Fatal("forbidden contract incorrect")
			}
		})
	}
}

func TestRequireShopCustomerMissingIdentityIsInternalError(t *testing.T) {
	response := httptest.NewRecorder()
	RequireShopCustomer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next called")
	})).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != 500 || !strings.Contains(response.Body.String(), `"code":"internal_error"`) {
		t.Fatal("missing identity contract incorrect")
	}
}
