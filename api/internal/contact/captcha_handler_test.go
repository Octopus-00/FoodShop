package contact

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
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

type captchaManagerStub struct {
	challenge      contactcaptcha.Challenge
	err            error
	creates        int
	invalidated    []string
	verification   contactcaptcha.VerificationResult
	verifyCalls    int
	verifiedID     string
	verifiedAnswer string
}

func (s *captchaManagerStub) Create() (contactcaptcha.Challenge, error) {
	s.creates++
	return s.challenge, s.err
}

func (s *captchaManagerStub) Invalidate(id string) bool {
	s.invalidated = append(s.invalidated, id)
	return true
}

func (s *captchaManagerStub) VerifyAndConsume(id, answer string) contactcaptcha.VerificationResult {
	s.verifyCalls++
	s.verifiedID = id
	s.verifiedAnswer = answer
	return s.verification
}

type captchaRendererStub struct {
	content []byte
	err     error
	codes   []string
}

func (s *captchaRendererStub) RenderPNG(code string) ([]byte, error) {
	s.codes = append(s.codes, code)
	return s.content, s.err
}

func TestCaptchaReturnsPNGAndSecurityHeadersWithoutClearCode(t *testing.T) {
	challenge := captchaTestChallenge()
	manager := &captchaManagerStub{challenge: challenge}
	handler := NewHandler(nil).WithCaptcha(manager, contactcaptcha.NewRenderer(), ratelimit.NewMemory(10, time.Hour))
	response := captchaRequest(handler, "192.0.2.1:1234", nil)

	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Type") != "image/png" ||
		response.Header().Get("Cache-Control") != "no-store, max-age=0" ||
		response.Header().Get("Pragma") != "no-cache" ||
		response.Header().Get("X-Content-Type-Options") != "nosniff" ||
		response.Header().Get("X-FoodShop-Captcha-ID") != challenge.ID ||
		response.Header().Get("X-FoodShop-Captcha-Expires-In") != "300" {
		t.Fatalf("headers=%v", response.Header())
	}
	configuration, err := png.DecodeConfig(bytes.NewReader(response.Body.Bytes()))
	if err != nil || configuration.Width != contactcaptcha.ImageWidth || configuration.Height != contactcaptcha.ImageHeight {
		t.Fatalf("PNG=%dx%d err=%v", configuration.Width, configuration.Height, err)
	}
	if bytes.Contains(response.Body.Bytes(), []byte(challenge.Code)) {
		t.Fatal("clear code leaked in PNG bytes")
	}
	for name, values := range response.Header() {
		if strings.Contains(strings.Join(values, ","), challenge.Code) {
			t.Fatalf("clear code leaked in header %s", name)
		}
	}
}

func TestCaptchaGenerationRateLimitIsTenPerFifteenMinutes(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	manager := &captchaManagerStub{challenge: captchaTestChallenge()}
	renderer := &captchaRendererStub{content: []byte("PNG")}
	handler := NewHandler(nil).WithCaptcha(manager, renderer,
		ratelimit.NewMemoryWithClock(captchaGenerationLimit, captchaGenerationWindow, func() time.Time { return now }))

	for attempt := 1; attempt <= captchaGenerationLimit; attempt++ {
		if status := captchaRequest(handler, "192.0.2.10:1234", nil).Code; status != http.StatusOK {
			t.Fatalf("attempt=%d status=%d", attempt, status)
		}
	}
	limited := captchaRequest(handler, "192.0.2.10:9999", nil)
	assertCaptchaError(t, limited, http.StatusTooManyRequests, "captcha_rate_limit_exceeded")
	if manager.creates != captchaGenerationLimit {
		t.Fatalf("creates=%d", manager.creates)
	}
	if status := captchaRequest(handler, "192.0.2.11:1234", nil).Code; status != http.StatusOK {
		t.Fatalf("different IP status=%d", status)
	}
	now = now.Add(captchaGenerationWindow)
	if status := captchaRequest(handler, "192.0.2.10:1234", nil).Code; status != http.StatusOK {
		t.Fatalf("expired window status=%d", status)
	}
}

func TestCaptchaGenerationUsesTrustedProxyAndIgnoresDirectSpoofing(t *testing.T) {
	challenge := captchaTestChallenge()
	trusted := clientip.NewResolver([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	trustedHandler := NewHandler(nil, trusted).WithCaptcha(
		&captchaManagerStub{challenge: challenge}, &captchaRendererStub{content: []byte("PNG")}, ratelimit.NewMemory(1, time.Hour))
	for _, forwarded := range []string{"198.51.100.1", "203.0.113.1"} {
		if status := captchaRequest(trustedHandler, "127.0.0.1:4000", map[string]string{"X-Real-IP": forwarded}).Code; status != http.StatusOK {
			t.Fatalf("trusted proxy client %s status=%d", forwarded, status)
		}
	}

	directHandler := NewHandler(nil).WithCaptcha(
		&captchaManagerStub{challenge: challenge}, &captchaRendererStub{content: []byte("PNG")}, ratelimit.NewMemory(1, time.Hour))
	if status := captchaRequest(directHandler, "192.0.2.20:4000", map[string]string{"X-Real-IP": "198.51.100.1"}).Code; status != http.StatusOK {
		t.Fatal(status)
	}
	limited := captchaRequest(directHandler, "192.0.2.20:5000", map[string]string{"X-Real-IP": "203.0.113.1"})
	assertCaptchaError(t, limited, http.StatusTooManyRequests, "captcha_rate_limit_exceeded")
}

func TestCaptchaManagerFailuresReturnNeutralUnavailable(t *testing.T) {
	for _, cause := range []error{contactcaptcha.ErrCapacity, contactcaptcha.ErrRandom, errors.New("SENSITIVE INTERNAL DETAIL")} {
		manager := &captchaManagerStub{err: cause}
		handler := NewHandler(nil).WithCaptcha(manager, &captchaRendererStub{}, ratelimit.NewMemory(10, time.Hour))
		response := captchaRequest(handler, "192.0.2.1:1234", nil)
		assertCaptchaError(t, response, http.StatusServiceUnavailable, "captcha_unavailable")
		if strings.Contains(response.Body.String(), cause.Error()) {
			t.Fatalf("internal cause leaked: %q", response.Body.String())
		}
	}
}

func TestCaptchaRendererFailureInvalidatesCreatedChallenge(t *testing.T) {
	challenge := captchaTestChallenge()
	manager := &captchaManagerStub{challenge: challenge}
	renderer := &captchaRendererStub{err: errors.New("SENSITIVE RENDERER DETAIL")}
	handler := NewHandler(nil).WithCaptcha(manager, renderer, ratelimit.NewMemory(10, time.Hour))
	response := captchaRequest(handler, "192.0.2.1:1234", nil)

	assertCaptchaError(t, response, http.StatusServiceUnavailable, "captcha_unavailable")
	if len(manager.invalidated) != 1 || manager.invalidated[0] != challenge.ID {
		t.Fatalf("invalidated=%v", manager.invalidated)
	}
	if strings.Contains(response.Body.String(), "SENSITIVE") || response.Header().Get("X-FoodShop-Captcha-ID") != "" {
		t.Fatalf("failure leaked details: headers=%v body=%q", response.Header(), response.Body.String())
	}
}

func TestCaptchaRejectsNonGETWhenCalledDirectly(t *testing.T) {
	handler := NewHandler(nil).WithCaptcha(
		&captchaManagerStub{challenge: captchaTestChallenge()}, &captchaRendererStub{content: []byte("PNG")}, ratelimit.NewMemory(10, time.Hour))
	request := httptest.NewRequest(http.MethodHead, "/contact/captcha", nil)
	response := httptest.NewRecorder()
	handler.Captcha(response, request)
	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("status=%d allow=%q", response.Code, response.Header().Get("Allow"))
	}
}

func captchaTestChallenge() contactcaptcha.Challenge {
	id := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x5a}, contactcaptcha.IDBytes))
	return contactcaptcha.Challenge{ID: id, Code: "2A7KQZ", ExpiresAt: time.Now().Add(contactcaptcha.Lifetime)}
}

func captchaRequest(handler *Handler, remote string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/contact/captcha", nil)
	request.RemoteAddr = remote
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.Captcha(response, request)
	return response
}

func assertCaptchaError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if response.Code != status || response.Header().Get("Content-Type") != "application/json" ||
		response.Header().Get("Cache-Control") != "no-store, max-age=0" ||
		response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("status=%d headers=%v body=%q", response.Code, response.Header(), response.Body.String())
	}
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload.Error.Code != code {
		t.Fatalf("payload=%q error=%v", response.Body.String(), err)
	}
}
