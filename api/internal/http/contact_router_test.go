package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/contact"
	"foodshop/api/internal/contactcaptcha"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/ratelimit"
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
			router, manager := newContactRouter(t, sender)
			challenge, err := manager.Create()
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(contactRouterJSON(challenge)))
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
	router, _ := newContactRouter(t, sender)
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

func TestContactCaptchaRouteIsPublicAndAllowsOnlyGET(t *testing.T) {
	router, _ := newContactRouter(t, &contactRouterSender{})
	for _, authenticated := range []bool{false, true} {
		request := httptest.NewRequest(http.MethodGet, "/contact/captcha", nil)
		request.RemoteAddr = "192.0.2.1:1234"
		if authenticated {
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("authenticated=%v status=%d content-type=%q", authenticated, response.Code, response.Header().Get("Content-Type"))
		}
	}

	for _, test := range []struct {
		method string
		allow  string
	}{
		{http.MethodHead, http.MethodGet},
		{http.MethodPost, "GET, HEAD"},
		{http.MethodPut, "GET, HEAD"},
		{http.MethodPatch, "GET, HEAD"},
		{http.MethodDelete, "GET, HEAD"},
	} {
		request := httptest.NewRequest(test.method, "/contact/captcha", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != test.allow {
			t.Fatalf("method=%s status=%d allow=%q", test.method, response.Code, response.Header().Get("Allow"))
		}
	}
}

func newContactRouter(t *testing.T, sender contact.Sender) (http.Handler, *contactcaptcha.Manager) {
	t.Helper()
	cookie := auth.CookieConfig{LocalHTTP: true}
	blocked := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "blocked", http.StatusUnauthorized) })
	}
	captchaManager, err := contactcaptcha.NewManager()
	if err != nil {
		t.Fatal(err)
	}
	contactHandler := contact.NewHandler(sender).WithCaptcha(captchaManager, contactcaptcha.NewRenderer(), ratelimit.NewMemory(10, 15*time.Minute))
	return NewRouter(
		auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
		blocked, blocked, ApplicationHandlers{Contact: contactHandler},
	), captchaManager
}

func contactRouterJSON(challenge contactcaptcha.Challenge) string {
	return fmt.Sprintf(`{"company":"","last_name":"Dupont","first_name":"Jean","address":"Rue 1","postal_locality":"1000 Lausanne","phone":"","email":"client@example.com","message":"Bonjour","privacy_accepted":true,"captcha_id":%q,"captcha_answer":%q}`, challenge.ID, challenge.Code)
}
