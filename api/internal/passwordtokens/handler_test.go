package passwordtokens

import (
	"context"
	"foodshop/api/internal/clientip"
	"foodshop/api/internal/ratelimit"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

type forgotDeliveryStub struct {
	calls  int
	emails []string
}

func (s *forgotDeliveryStub) Forgot(_ context.Context, email string) {
	s.calls++
	s.emails = append(s.emails, email)
}

func (s *forgotDeliveryStub) AdminInvitation(context.Context, Actor, int64) error { return nil }
func (s *forgotDeliveryStub) AdminReset(context.Context, Actor, int64) error      { return nil }

func TestPasswordHTTPStrictnessAndOpaqueForgot(t *testing.T) {
	store := &deliveryStore{}
	tokens := NewService(store, func(string) (string, error) { return "hash", nil })
	delivery := NewDeliveryService(tokens, finderStub{err: context.Canceled}, &mailStub{}, "http://localhost:4200")
	h := NewHandler(tokens, delivery, nil)
	for _, body := range []string{`{"email":"unknown@example.invalid"}`, `{"email":"bad"}`} {
		r := httptest.NewRequest("POST", "/auth/forgot-password", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Forgot(w, r)
		if w.Code != 202 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code)
		}
	}
	for _, body := range []string{`{"email":"a@b.invalid","email":"b@b.invalid"}`, `{"email":"a@b.invalid","extra":1}`, `{"email":"a@b.invalid"}{}`} {
		r := httptest.NewRequest("POST", "/auth/forgot-password", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Forgot(w, r)
		if w.Code != 400 {
			t.Fatalf("body=%s status=%d", body, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/auth/forgot-password", strings.NewReader(`{"email":"a@b.invalid"}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	h.Forgot(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatal(w.Code)
	}
}

func TestForgotPasswordRateLimitPolicy(t *testing.T) {
	if forgotEmailLimit != 5 || forgotIPLimit != 30 || forgotLimitWindow != 15*time.Minute {
		t.Fatal("forgot-password rate-limit policy changed")
	}
}

func TestForgotPasswordLimitsManyEmailsByTrustedClientIP(t *testing.T) {
	delivery := &forgotDeliveryStub{}
	resolver := clientip.NewResolver([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	handler := NewHandler(nil, delivery, nil, resolver)
	handler.ipLimiter = ratelimit.NewMemory(2, time.Hour)
	handler.emailLimiter = ratelimit.NewMemory(10, time.Hour)
	for index, email := range []string{"one@example.invalid", "two@example.invalid", "three@example.invalid"} {
		request := forgotRequestForTest(email, "127.0.0.1:4000", "198.51.100.8")
		response := httptest.NewRecorder()
		handler.Forgot(response, request)
		if response.Code != http.StatusAccepted {
			t.Fatalf("request %d status=%d", index, response.Code)
		}
	}
	if delivery.calls != 2 {
		t.Fatalf("delivery calls=%d", delivery.calls)
	}
}

func TestForgotPasswordLimitsSameEmailAcrossClientIPs(t *testing.T) {
	delivery := &forgotDeliveryStub{}
	resolver := clientip.NewResolver([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	handler := NewHandler(nil, delivery, nil, resolver)
	handler.ipLimiter = ratelimit.NewMemory(10, time.Hour)
	handler.emailLimiter = ratelimit.NewMemory(1, time.Hour)
	for _, address := range []string{"198.51.100.1", "203.0.113.1"} {
		response := httptest.NewRecorder()
		handler.Forgot(response, forgotRequestForTest("Target@Example.invalid", "127.0.0.1:4000", address))
		if response.Code != http.StatusAccepted || response.Body.String() != "{\"message\":\"Si un compte correspond à cette adresse, un lien a été envoyé.\"}\n" {
			t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
		}
	}
	if delivery.calls != 1 || len(delivery.emails) != 1 || delivery.emails[0] != "target@example.invalid" {
		t.Fatalf("delivery=%#v", delivery)
	}
}

func TestForgotPasswordDirectClientCannotSpoofIPLimit(t *testing.T) {
	delivery := &forgotDeliveryStub{}
	handler := NewHandler(nil, delivery, nil)
	handler.ipLimiter = ratelimit.NewMemory(1, time.Hour)
	handler.emailLimiter = ratelimit.NewMemory(10, time.Hour)
	for _, address := range []string{"198.51.100.1", "203.0.113.1"} {
		request := forgotRequestForTest(address+"@example.invalid", "192.0.2.50:4000", address)
		request.Header.Set("X-Forwarded-For", address)
		response := httptest.NewRecorder()
		handler.Forgot(response, request)
		if response.Code != http.StatusAccepted {
			t.Fatal(response.Code)
		}
	}
	if delivery.calls != 1 {
		t.Fatal(delivery.calls)
	}
}

func forgotRequestForTest(email, remoteAddr, realIP string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/auth/forgot-password", strings.NewReader(`{"email":"`+email+`"}`))
	request.Header.Set("Content-Type", "application/json")
	if realIP != "" {
		request.Header.Set("X-Real-IP", realIP)
	}
	request.RemoteAddr = remoteAddr
	return request
}

func TestSetAndResetPasswordHTTPSelectExpectedPurpose(t *testing.T) {
	raw, _, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		handler func(*Handler, http.ResponseWriter, *http.Request)
		purpose Purpose
	}{
		{"set", (*Handler).Set, PurposeInvitation},
		{"reset", (*Handler).Reset, PurposeReset},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &storeStub{}
			service := NewService(store, func(password string) (string, error) {
				if password != "12345678" {
					t.Fatal("password transformed")
				}
				return "hash", nil
			})
			h := NewHandler(service, nil, nil)
			r := httptest.NewRequest("POST", "/auth/password", strings.NewReader(`{"token":"`+raw+`","password":"12345678"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			test.handler(h, w, r)
			if w.Code != http.StatusNoContent || store.consumed.Purpose != test.purpose {
				t.Fatalf("status=%d purpose=%q", w.Code, store.consumed.Purpose)
			}
		})
	}
}
