package http

import (
	"context"
	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/companies"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"net/http"
	"net/http/httptest"
	"testing"
)

type companiesReaderStub struct{ calls int }

func (s *companiesReaderStub) List(context.Context, companies.ListInput) (companies.ListResult, error) {
	s.calls++
	return companies.ListResult{Items: []companies.Company{}}, nil
}
func TestAdminCompaniesAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role    string
		cookie        bool
		err           error
		status, calls int
	}{{"admin", "ADMIN", true, nil, 200, 1}, {"individual", "USER", true, nil, 403, 0}, {"company", "USER", true, nil, 403, 0}, {"employee", "EMPLOYEE", true, nil, 403, 0}, {"anonymous", "", false, nil, 401, 0}, {"invalid", "", true, sessions.ErrInvalidSession, 401, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			reader := &companiesReaderStub{}
			validator := &categorySessionDouble{identity: sessions.Identity{UserID: 1, Role: tc.role}, sessionErr: tc.err}
			cfg := auth.CookieConfig{LocalHTTP: true}
			router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), AdminHandlers{Companies: companies.NewHandler(reader)})
			request := httptest.NewRequest("GET", "/admin/companies", nil)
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
