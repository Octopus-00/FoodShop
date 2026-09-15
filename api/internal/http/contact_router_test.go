package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/contact"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/subcategories"
)

type contactRouterSender struct{ calls int }

func (s *contactRouterSender) SendContactMessage(context.Context, contact.Message) error {
	s.calls++
	return nil
}

func TestContactRouteIsPublicForAnonymousAndAuthenticatedSessions(t *testing.T) {
	for _, authenticated := range []bool{false, true} {
		t.Run(map[bool]string{false: "anonymous", true: "authenticated"}[authenticated], func(t *testing.T) {
			sender := &contactRouterSender{}
			router := newContactRouter(sender)
			request := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(`{"company":"","last_name":"Dupont","first_name":"Jean","address":"Rue 1","postal_locality":"1000 Lausanne","phone":"","email":"client@example.com","message":"Bonjour","privacy_accepted":true}`))
			request.Header.Set("Content-Type", "application/json")
			request.RemoteAddr = "192.0.2.1:1234"
			if authenticated {
				request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusAccepted || sender.calls != 1 {
				t.Fatalf("status=%d calls=%d", response.Code, sender.calls)
			}
		})
	}
}

func TestContactRouteAllowsOnlyPost(t *testing.T) {
	sender := &contactRouterSender{}
	router := newContactRouter(sender)
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		request := httptest.NewRequest(method, "/contact", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodPost {
			t.Fatalf("method=%s status=%d allow=%q", method, response.Code, response.Header().Get("Allow"))
		}
	}
	if sender.calls != 0 {
		t.Fatal("refused method reached handler")
	}
}

func newContactRouter(sender contact.Sender) http.Handler {
	cookie := auth.CookieConfig{LocalHTTP: true}
	blocked := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "blocked", http.StatusUnauthorized) })
	}
	return NewRouter(
		auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
		blocked, blocked, ApplicationHandlers{Contact: contact.NewHandler(sender)},
	)
}
