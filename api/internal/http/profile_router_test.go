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
	"foodshop/api/internal/products"
	"foodshop/api/internal/profile"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type profileProcessorStub struct{ calls int }

func (p *profileProcessorStub) Get(_ context.Context, identity profile.Identity) (profile.Profile, error) {
	p.calls++
	if identity.Role != "USER" || identity.CustomerType != "INDIVIDUAL" {
		return profile.Profile{}, profile.ErrForbidden
	}
	return profile.Profile{FirstName: "Profil", LastName: "Test", Email: "profile@example.invalid"}, nil
}

func TestProfileRouteAuthorization(t *testing.T) {
	tests := []struct {
		name, role, customerType string
		cookie                   bool
		status, calls            int
	}{
		{"individual", "USER", "INDIVIDUAL", true, 200, 1},
		{"company", "USER", "COMPANY", true, 403, 1},
		{"employee", "EMPLOYEE", "INDIVIDUAL", true, 403, 1},
		{"admin", "ADMIN", "INDIVIDUAL", true, 403, 1},
		{"anonymous", "", "", false, 401, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			processor := &profileProcessorStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: test.role, CustomerType: test.customerType}}
			router := profileTestRouter(processor, validator)
			request := httptest.NewRequest(http.MethodGet, "/profile", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || processor.calls != test.calls || validator.csrfCalls != 0 {
				t.Fatalf("status=%d calls=%d csrf=%d", response.Code, processor.calls, validator.csrfCalls)
			}
		})
	}
}

func TestProfileRouteExposesNoMutation(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			processor := &profileProcessorStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"}}
			request := httptest.NewRequest(method, "/profile", nil)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			response := httptest.NewRecorder()
			profileTestRouter(processor, validator).ServeHTTP(response, request)
			if response.Code != http.StatusMethodNotAllowed || processor.calls != 0 || validator.validateCalls != 0 || validator.csrfCalls != 0 {
				t.Fatalf("status=%d calls=%d validate=%d csrf=%d", response.Code, processor.calls, validator.validateCalls, validator.csrfCalls)
			}
		})
	}
}

func profileTestRouter(processor profile.Processor, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(
		auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil),
		orders.NewHandler(nil), auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config),
		AdminHandlers{Profile: profile.NewHandler(processor)},
	)
}
