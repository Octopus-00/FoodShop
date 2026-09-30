package contact

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/clientip"
	"foodshop/api/internal/contactcaptcha"
	"foodshop/api/internal/ratelimit"
)

type senderStub struct {
	calls   int
	message Message
	err     error
}

func (s *senderStub) SendContactMessage(_ context.Context, message Message) error {
	s.calls++
	s.message = message
	return s.err
}

func validJSON() string {
	challenge := captchaTestChallenge()
	return validJSONFor(challenge.ID, challenge.Code)
}

func validJSONFor(captchaID, captchaAnswer string) string {
	return fmt.Sprintf(`{"company":"Petracca SA","last_name":"Dupont","first_name":"Jean","address":"Rue Exemple 1","postal_locality":"1800 Vevey","phone":"+41 21 000 00 00","email":"client@example.com","message":"Bonjour été","privacy_accepted":true,"captcha_id":%q,"captcha_answer":%q}`, captchaID, captchaAnswer)
}

func validCaptchaHandler(sender Sender) *Handler {
	return NewHandler(sender).WithCaptcha(&captchaManagerStub{verification: contactcaptcha.VerificationValid}, nil, nil)
}

func request(t *testing.T, handler *Handler, body, contentType, remote string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(body))
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	r.RemoteAddr = remote
	w := httptest.NewRecorder()
	handler.Send(w, r)
	return w
}

func TestHandlerAcceptsValidMessageAndReturns202(t *testing.T) {
	sender := &senderStub{}
	h := validCaptchaHandler(sender)
	w := request(t, h, validJSON(), "application/json; charset=UTF-8", "192.0.2.1:1234")
	if w.Code != http.StatusAccepted || sender.calls != 1 || sender.message.Email != "client@example.com" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d calls=%d message=%#v", w.Code, sender.calls, sender.message)
	}
	var body map[string]string
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body["message"] != "Votre message a bien été envoyé." {
		t.Fatal(w.Body.String())
	}
}

func TestHandlerStrictJSON(t *testing.T) {
	cases := []struct {
		name, body, contentType string
		status                  int
	}{
		{"content type", validJSON(), "text/plain", 415},
		{"missing content type", validJSON(), "", 415},
		{"invalid", `{`, "application/json", 400},
		{"non object", `[]`, "application/json", 400},
		{"unknown", strings.Replace(validJSON(), `"company":`, `"unknown":1,"company":`, 1), "application/json", 400},
		{"duplicate", strings.Replace(validJSON(), `"company":`, `"company":"A","company":`, 1), "application/json", 400},
		{"trailing", validJSON() + `{}`, "application/json", 400},
		{"invalid utf8", string([]byte{'{', 0xff, '}'}), "application/json", 400},
		{"too large", `{"message":"` + strings.Repeat("a", maxBodyBytes) + `"}`, "application/json", 413},
	}
	for index, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			sender := &senderStub{}
			w := request(t, validCaptchaHandler(sender), test.body, test.contentType, "192.0.2."+string(rune('A'+index))+":1234")
			if w.Code != test.status || sender.calls != 0 {
				t.Fatalf("status=%d calls=%d", w.Code, sender.calls)
			}
		})
	}
}

func TestHandlerRateLimitUsesRemoteIPAndHasDeterministicWindow(t *testing.T) {
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	sender := &senderStub{}
	h := validCaptchaHandler(sender)
	h.limiter = ratelimit.NewMemoryWithClock(3, 15*time.Minute, func() time.Time { return now })
	for range 3 {
		if status := request(t, h, validJSON(), "application/json", "192.0.2.10:1234").Code; status != 202 {
			t.Fatal(status)
		}
	}
	if status := request(t, h, validJSON(), "application/json", "192.0.2.10:9999").Code; status != 429 {
		t.Fatal(status)
	}
	if status := request(t, h, validJSON(), "application/json", "192.0.2.11:1234").Code; status != 202 {
		t.Fatal("different IP rejected", status)
	}
	now = now.Add(15 * time.Minute)
	if status := request(t, h, validJSON(), "application/json", "192.0.2.10:1234").Code; status != 202 {
		t.Fatal("window did not expire", status)
	}
}

func TestHandlerRateLimitIgnoresSpoofedHeadersFromDirectClient(t *testing.T) {
	sender := &senderStub{}
	handler := validCaptchaHandler(sender)
	handler.limiter = ratelimit.NewMemory(1, time.Hour)
	for index, address := range []string{"198.51.100.1", "203.0.113.1"} {
		r := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(validJSON()))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Real-IP", address)
		r.Header.Set("X-Forwarded-For", address)
		r.RemoteAddr = "192.0.2.50:" + string(rune('1'+index))
		w := httptest.NewRecorder()
		handler.Send(w, r)
		expected := http.StatusAccepted
		if index == 1 {
			expected = http.StatusTooManyRequests
		}
		if w.Code != expected {
			t.Fatalf("request %d status=%d", index, w.Code)
		}
	}
	if sender.calls != 1 {
		t.Fatal(sender.calls)
	}
}

func TestHandlerRateLimitUsesRealIPFromTrustedProxy(t *testing.T) {
	sender := &senderStub{}
	resolver := clientip.NewResolver([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	handler := NewHandler(sender, resolver).WithCaptcha(&captchaManagerStub{verification: contactcaptcha.VerificationValid}, nil, nil)
	handler.limiter = ratelimit.NewMemory(1, time.Hour)
	for _, address := range []string{"198.51.100.1", "203.0.113.1"} {
		r := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(validJSON()))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Real-IP", address)
		r.RemoteAddr = "127.0.0.1:4000"
		w := httptest.NewRecorder()
		handler.Send(w, r)
		if w.Code != http.StatusAccepted {
			t.Fatal(w.Code)
		}
	}
	if sender.calls != 2 {
		t.Fatal(sender.calls)
	}
}

func TestHandlerReturnsNeutralDeliveryFailure(t *testing.T) {
	sender := &senderStub{err: ErrDelivery}
	w := request(t, validCaptchaHandler(sender), validJSON(), "application/json", "192.0.2.1:1234")
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "SMTP") || strings.Contains(w.Body.String(), "recipient") {
		t.Fatal(w.Code, w.Body.String())
	}
}
