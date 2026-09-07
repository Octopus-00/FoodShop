package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/settings"
	"foodshop/api/internal/subcategories"
)

type sellerRouterService struct{ gets, updates, logoGets, logoRemoves int }

func (s *sellerRouterService) Get(context.Context) (settings.SellerSettings, error) {
	s.gets++
	return settings.SellerSettings{LegalName: "FOODSHOP SARL", Address: "A", PostalCode: "1", Locality: "V", Country: "CH", Email: "a@b.ch", Phone: "1", UpdatedAt: time.Now()}, nil
}
func (s *sellerRouterService) Update(context.Context, settings.UpdateSellerSettingsInput) (settings.SellerSettings, error) {
	s.updates++
	return settings.SellerSettings{UpdatedAt: time.Now()}, nil
}
func (s *sellerRouterService) ReplaceLogo(context.Context, io.Reader) (settings.SellerSettings, error) {
	return settings.SellerSettings{}, nil
}
func (s *sellerRouterService) RemoveLogo(context.Context) (settings.SellerSettings, error) {
	s.logoRemoves++
	return settings.SellerSettings{}, nil
}
func (s *sellerRouterService) GetLogo(context.Context) (settings.LogoImage, error) {
	s.logoGets++
	return settings.LogoImage{}, settings.ErrSellerSettingsNotFound
}

func sellerRouter(service *sellerRouterService, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, config), auth.RequireMutationAuthentication(validator, config), AdminHandlers{Settings: settings.NewHandler(service)})
}

func TestSellerSettingsRouterAuthorization(t *testing.T) {
	for _, test := range []struct {
		name, method, role, csrf string
		sessionErr               error
		status, calls            int
	}{{"get admin", "GET", "ADMIN", "", nil, 200, 1}, {"get user", "GET", "USER", "", nil, 403, 0}, {"get anonymous", "GET", "", "", sessions.ErrInvalidSession, 401, 0}, {"put csrf", "PUT", "ADMIN", "", nil, 403, 0}, {"put user", "PUT", "USER", "VALID_CSRF", nil, 403, 0}} {
		t.Run(test.name, func(t *testing.T) {
			service := &sellerRouterService{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}, sessionErr: test.sessionErr}
			body := ""
			if test.method == "PUT" {
				body = `{"legal_name":"A","address":"A","postal_code":"1","locality":"V","country":"CH","uid":null,"vat_number":null,"email":"a@b.ch","phone":"1","expected_updated_at":"2026-09-07T10:00:00Z"}`
			}
			request := httptest.NewRequest(test.method, "/admin/settings/seller", strings.NewReader(body))
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			if test.method == "PUT" {
				request.Header.Set("Content-Type", "application/json")
			}
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			writer := httptest.NewRecorder()
			sellerRouter(service, validator).ServeHTTP(writer, request)
			calls := service.gets + service.updates
			if writer.Code != test.status || calls != test.calls {
				t.Fatalf("code=%d calls=%d", writer.Code, calls)
			}
		})
	}
}

func TestSellerLogoRouterAuthorization(t *testing.T) {
	tests := []struct {
		name, method, role, csrf string
		status, calls            int
	}{
		{"get user", "GET", "USER", "", 403, 0},
		{"put without csrf", "PUT", "ADMIN", "", 403, 0},
		{"delete user", "DELETE", "USER", "VALID_CSRF", 403, 0},
		{"delete admin", "DELETE", "ADMIN", "VALID_CSRF", 204, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &sellerRouterService{}
			validator := &categorySessionDouble{identity: sessions.Identity{Role: test.role}}
			request := httptest.NewRequest(test.method, "/admin/settings/seller/logo", nil)
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			if test.csrf != "" {
				request.Header.Set("X-CSRF-Token", test.csrf)
			}
			writer := httptest.NewRecorder()
			sellerRouter(service, validator).ServeHTTP(writer, request)
			if calls := service.logoGets + service.logoRemoves; writer.Code != test.status || calls != test.calls {
				t.Fatalf("code=%d calls=%d", writer.Code, calls)
			}
		})
	}
}
