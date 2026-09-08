package http

import (
	"context"
	"encoding/json"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/users"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type adminUsersReaderStub struct{ calls int }

func (s *adminUsersReaderStub) ListAdmin(context.Context, users.AdminListInput) (users.AdminListResult, error) {
	s.calls++
	return users.AdminListResult{Items: []users.AdminUser{}, Total: 0}, nil
}

type adminUsersCreatorStub struct{ calls int }

func (s *adminUsersCreatorStub) Create(context.Context, users.AdminCreateActor, users.AdminCreateInput) (users.AdminCreatedUser, error) {
	s.calls++
	return users.AdminCreatedUser{ID: 42, Email: "created@example.invalid", FirstName: "Created", LastName: "User", Role: users.RoleAdmin, CustomerType: users.CustomerIndividual, Active: true}, nil
}

type adminUsersDetailStub struct{ getCalls, updateCalls, activateCalls, deactivateCalls int }

func (s *adminUsersDetailStub) Get(context.Context, users.AdminCreateActor, int64) (users.AdminCreatedUser, error) {
	s.getCalls++
	return users.AdminCreatedUser{ID: 42, Email: "detail@example.invalid", FirstName: "Detail", LastName: "User", Role: users.RoleAdmin, CustomerType: users.CustomerIndividual, Active: true}, nil
}

func (s *adminUsersDetailStub) Update(context.Context, users.AdminCreateActor, int64, users.AdminUpdateInput) (users.AdminCreatedUser, error) {
	s.updateCalls++
	return users.AdminCreatedUser{ID: 42, Email: "detail@example.invalid", FirstName: "Detail", LastName: "User", Role: users.RoleAdmin, CustomerType: users.CustomerIndividual, Active: true}, nil
}

func (s *adminUsersDetailStub) Deactivate(context.Context, users.AdminCreateActor, int64, time.Time) error {
	s.deactivateCalls++
	return nil
}

func (s *adminUsersDetailStub) Activate(context.Context, users.AdminCreateActor, int64, time.Time) error {
	s.activateCalls++
	return nil
}

func adminUsersIdentityReader(ctx context.Context) (users.AdminCreateActor, bool) {
	identity, ok := auth.IdentityFromContext(ctx)
	return users.AdminCreateActor{UserID: identity.UserID, Role: identity.Role}, ok
}
func TestAdminUsersAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role    string
		cookie        bool
		err           error
		status, calls int
	}{{"admin", "ADMIN", true, nil, 200, 1}, {"individual", "USER", true, nil, 403, 0}, {"company", "USER", true, nil, 403, 0}, {"employee", "EMPLOYEE", true, nil, 403, 0}, {"anonymous", "", false, nil, 401, 0}, {"invalid", "", true, sessions.ErrInvalidSession, 401, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			reader := &adminUsersReaderStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: tc.role}, sessionErr: tc.err}
			cfg := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Users: users.NewAdminHandler(reader)})
			request := httptest.NewRequest("GET", "/admin/users", nil)
			if tc.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, request)
			if w.Code != tc.status || reader.calls != tc.calls || validator.csrfCalls != 0 {
				t.Fatalf("status=%d calls=%d csrf=%d", w.Code, reader.calls, validator.csrfCalls)
			}
		})
	}
}

func TestAdminUsersCreateAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, customerType string
		cookie, csrf             bool
		status, calls            int
	}{
		{"admin", "ADMIN", "INDIVIDUAL", true, true, 201, 1},
		{"admin_without_csrf", "ADMIN", "INDIVIDUAL", true, false, 403, 0},
		{"individual", "USER", "INDIVIDUAL", true, true, 403, 0},
		{"company", "USER", "COMPANY", true, true, 403, 0},
		{"employee", "EMPLOYEE", "INDIVIDUAL", true, true, 403, 0},
		{"anonymous", "", "", false, true, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			creator := &adminUsersCreatorStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: test.customerType}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := users.NewAdminHandler(&adminUsersReaderStub{}).WithCreate(creator, adminUsersIdentityReader)
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Users: handler})
			body, _ := json.Marshal(map[string]interface{}{
				"role": "ADMIN", "customer_type": "INDIVIDUAL", "customer_number": nil,
				"email": "created@example.invalid", "password": "fictitious initial password",
				"first_name": "Created", "last_name": "User", "phone": nil,
				"address": nil, "postal_code": nil, "locality": nil, "country": nil,
			})
			request := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(string(body)))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf {
				request.Header.Set("X-CSRF-Token", "VALID_CSRF")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || creator.calls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, creator.calls)
			}
		})
	}
}

func TestAdminUsersMethodMatrix(t *testing.T) {
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: "ADMIN", CustomerType: "INDIVIDUAL"}}
	cfg := auth.CookieConfig{LocalHTTP: true}
	handler := users.NewAdminHandler(&adminUsersReaderStub{}).WithCreate(&adminUsersCreatorStub{}, adminUsersIdentityReader)
	router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Users: handler})
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		request := httptest.NewRequest(method, "/admin/users", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s status=%d", method, response.Code)
		}
	}
}

func TestAdminUserDetailAuthorization(t *testing.T) {
	for _, test := range []struct {
		name, role, customerType string
		cookie                   bool
		status, calls            int
	}{
		{"admin", "ADMIN", "INDIVIDUAL", true, 200, 1},
		{"individual", "USER", "INDIVIDUAL", true, 403, 0},
		{"company", "USER", "COMPANY", true, 403, 0},
		{"employee", "EMPLOYEE", "INDIVIDUAL", true, 403, 0},
		{"anonymous", "", "", false, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			detail := &adminUsersDetailStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: test.customerType}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := users.NewAdminHandler(&adminUsersReaderStub{}).WithDetailUpdate(detail, adminUsersIdentityReader)
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Users: handler})
			request := httptest.NewRequest(http.MethodGet, "/admin/users/42", nil)
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || detail.getCalls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, detail.getCalls)
			}
		})
	}
}

func TestAdminUserUpdateAuthorizationAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name, role, customerType string
		cookie, csrf             bool
		status, calls            int
	}{
		{"admin", "ADMIN", "INDIVIDUAL", true, true, 200, 1},
		{"admin_without_csrf", "ADMIN", "INDIVIDUAL", true, false, 403, 0},
		{"individual", "USER", "INDIVIDUAL", true, true, 403, 0},
		{"company", "USER", "COMPANY", true, true, 403, 0},
		{"employee", "EMPLOYEE", "INDIVIDUAL", true, true, 403, 0},
		{"anonymous", "", "", false, true, 401, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			detail := &adminUsersDetailStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: test.customerType}}
			cfg := auth.CookieConfig{LocalHTTP: true}
			handler := users.NewAdminHandler(&adminUsersReaderStub{}).WithDetailUpdate(detail, adminUsersIdentityReader)
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Users: handler})
			body := `{"customer_number":null,"email":"detail@example.invalid","first_name":"Detail","last_name":"User","phone":null,"address":null,"postal_code":null,"locality":null,"country":null,"expected_updated_at":"2026-09-09T10:00:00Z"}`
			request := httptest.NewRequest(http.MethodPut, "/admin/users/42", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			if test.csrf {
				request.Header.Set("X-CSRF-Token", "VALID_CSRF")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || detail.updateCalls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, detail.updateCalls)
			}
		})
	}
}

func TestAdminUserActivationAuthorizationAndCSRF(t *testing.T) {
	for _, action := range []string{"activate", "deactivate"} {
		for _, test := range []struct {
			name, role, customerType string
			cookie, csrf             bool
			status, calls            int
		}{
			{"admin", "ADMIN", "INDIVIDUAL", true, true, 204, 1},
			{"admin_without_csrf", "ADMIN", "INDIVIDUAL", true, false, 403, 0},
			{"individual", "USER", "INDIVIDUAL", true, true, 403, 0},
			{"company", "USER", "COMPANY", true, true, 403, 0},
			{"employee", "EMPLOYEE", "INDIVIDUAL", true, true, 403, 0},
			{"anonymous", "", "", false, true, 401, 0},
		} {
			t.Run(action+"_"+test.name, func(t *testing.T) {
				activation := &adminUsersDetailStub{}
				validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: test.role, CustomerType: test.customerType}}
				cfg := auth.CookieConfig{LocalHTTP: true}
				handler := users.NewAdminHandler(&adminUsersReaderStub{}).
					WithDetailUpdate(activation, adminUsersIdentityReader).
					WithActivation(activation)
				router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Users: handler})
				request := httptest.NewRequest(http.MethodPost, "/admin/users/42/"+action, strings.NewReader(`{"expected_updated_at":"2026-09-09T10:00:00Z"}`))
				request.Header.Set("Content-Type", "application/json")
				if test.cookie {
					request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
				}
				if test.csrf {
					request.Header.Set("X-CSRF-Token", "VALID_CSRF")
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				calls := activation.activateCalls + activation.deactivateCalls
				if response.Code != test.status || calls != test.calls {
					t.Fatalf("status=%d calls=%d", response.Code, calls)
				}
			})
		}
	}
}
