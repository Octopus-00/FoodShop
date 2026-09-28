package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"foodshop/api/internal/clientip"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"foodshop/api/internal/ratelimit"
	"foodshop/api/internal/sessions"
)

// La suite distingue les deux budgets indépendants IP et identifiant canonique. Les horloges et
// proxys injectés vérifient la propriété de sécurité sans dépendre du temps réel.
func TestLoginRateLimitPolicy(t *testing.T) {
	if loginIPLimit != 30 || loginIdentifierLimit != 10 || loginLimitWindow != 15*time.Minute {
		t.Fatal("login rate-limit policy changed")
	}
}

func TestLoginRateLimitByRemoteIPBeforeAuthentication(t *testing.T) {
	const limit = 7
	var authenticationCalls atomic.Int64
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls.Add(1)
		return AuthenticatedUser{}, ErrInvalidCredentials
	}), rejectingSessionManager{}, CookieConfig{})
	handler.loginIPLimiter = ratelimit.NewMemory(limit, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(100, time.Hour)

	statuses := concurrentLogins(t, handler, 40, func(index int) (string, string) {
		return fmt.Sprintf("person-%d@example.invalid", index), "192.0.2.10:" + fmt.Sprint(2000+index)
	})
	assertLoginStatuses(t, statuses, limit, 40-limit)
	if got := authenticationCalls.Load(); got != limit {
		t.Fatalf("Authenticate called %d times, want %d", got, limit)
	}
}

func TestLoginRateLimitByCanonicalIdentifierAcrossRemoteIPs(t *testing.T) {
	const limit = 5
	var authenticationCalls atomic.Int64
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls.Add(1)
		return AuthenticatedUser{}, ErrInvalidCredentials
	}), rejectingSessionManager{}, CookieConfig{})
	handler.loginIPLimiter = ratelimit.NewMemory(100, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(limit, time.Hour)

	statuses := concurrentLogins(t, handler, 30, func(index int) (string, string) {
		email := "Target@Example.invalid"
		if index%2 == 0 {
			email = "target@example.invalid"
		}
		return email, fmt.Sprintf("198.51.100.%d:443", index+1)
	})
	assertLoginStatuses(t, statuses, limit, 30-limit)
	if got := authenticationCalls.Load(); got != limit {
		t.Fatalf("Authenticate called %d times, want %d", got, limit)
	}
}

func TestLoginRateLimitKeepsDifferentIPsAndIdentifiersIndependent(t *testing.T) {
	var authenticationCalls atomic.Int64
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls.Add(1)
		return AuthenticatedUser{}, ErrInvalidCredentials
	}), rejectingSessionManager{}, CookieConfig{})
	handler.loginIPLimiter = ratelimit.NewMemory(1, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(1, time.Hour)

	statuses := concurrentLogins(t, handler, 20, func(index int) (string, string) {
		return fmt.Sprintf("person-%d@example.invalid", index), fmt.Sprintf("203.0.113.%d:443", index+1)
	})
	assertLoginStatuses(t, statuses, 20, 0)
	if authenticationCalls.Load() != 20 {
		t.Fatal("independent attempts did not all reach Authenticate")
	}
}

func TestLoginRateLimitIgnoresUntrustedForwardedAddress(t *testing.T) {
	var authenticationCalls int
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls++
		return AuthenticatedUser{}, ErrInvalidCredentials
	}), rejectingSessionManager{}, CookieConfig{})
	handler.loginIPLimiter = ratelimit.NewMemory(1, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(10, time.Hour)

	first := loginRequestForTest(t, "first@example.invalid", "192.0.2.40:1000")
	first.Header.Set("X-Forwarded-For", "198.51.100.1")
	first.Header.Set("X-Real-IP", "198.51.100.2")
	second := loginRequestForTest(t, "second@example.invalid", "192.0.2.40:2000")
	second.Header.Set("X-Forwarded-For", "203.0.113.1")
	second.Header.Set("X-Real-IP", "203.0.113.2")
	firstResponse, secondResponse := httptest.NewRecorder(), httptest.NewRecorder()
	handler.Login(firstResponse, first)
	handler.Login(secondResponse, second)
	if firstResponse.Code != http.StatusUnauthorized || secondResponse.Code != http.StatusTooManyRequests || authenticationCalls != 1 {
		t.Fatal("forwarded address bypassed the RemoteAddr limit")
	}
}

func TestLoginRateLimitUsesRealIPFromTrustedProxy(t *testing.T) {
	var authenticationCalls int
	resolver := clientip.NewResolver([]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls++
		return AuthenticatedUser{}, ErrInvalidCredentials
	}), rejectingSessionManager{}, CookieConfig{}, resolver)
	handler.loginIPLimiter = ratelimit.NewMemory(1, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(10, time.Hour)
	for index, address := range []string{"198.51.100.1", "203.0.113.1"} {
		request := loginRequestForTest(t, fmt.Sprintf("person-%d@example.invalid", index), "127.0.0.1:4000")
		request.Header.Set("X-Real-IP", address)
		response := httptest.NewRecorder()
		handler.Login(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatal(response.Code)
		}
	}
	if authenticationCalls != 2 {
		t.Fatal(authenticationCalls)
	}
}

func TestLoginRateLimitResponseIsNeutralForCredentialFailures(t *testing.T) {
	for _, credentialState := range []string{"unknown account", "wrong password", "disabled account"} {
		t.Run(credentialState, func(t *testing.T) {
			handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
				return AuthenticatedUser{}, ErrInvalidCredentials
			}), rejectingSessionManager{}, CookieConfig{})
			handler.loginIPLimiter = ratelimit.NewMemory(10, time.Hour)
			handler.loginIDLimiter = ratelimit.NewMemory(1, time.Hour)
			first := httptest.NewRecorder()
			handler.Login(first, loginRequestForTest(t, "same@example.invalid", "192.0.2.1:1000"))
			second := httptest.NewRecorder()
			handler.Login(second, loginRequestForTest(t, "SAME@example.invalid", "192.0.2.2:1000"))
			if first.Code != http.StatusUnauthorized || second.Code != http.StatusTooManyRequests {
				t.Fatal("unexpected rate-limit sequence")
			}
			var response loginErrorResponse
			if json.Unmarshal(second.Body.Bytes(), &response) != nil ||
				response.Error.Code != "rate_limit_exceeded" ||
				response.Error.Message != "Trop de tentatives de connexion. Réessayez plus tard." {
				t.Fatal("rate-limit response is not neutral")
			}
			if second.Header().Get("Retry-After") != "" || second.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("unexpected rate-limit headers")
			}
		})
	}
}

func TestSuccessfulLoginDoesNotResetIdentifierWindow(t *testing.T) {
	var authenticationCalls int
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls++
		return AuthenticatedUser{ID: 42, Email: "person@example.invalid"}, nil
	}), successfulSessionManager{}, CookieConfig{LocalHTTP: true})
	handler.loginIPLimiter = ratelimit.NewMemory(10, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(1, time.Hour)

	first := httptest.NewRecorder()
	handler.Login(first, loginRequestForTest(t, "person@example.invalid", "192.0.2.1:1000"))
	second := httptest.NewRecorder()
	handler.Login(second, loginRequestForTest(t, "PERSON@example.invalid", "192.0.2.2:1000"))
	if first.Code != http.StatusOK || second.Code != http.StatusTooManyRequests || authenticationCalls != 1 {
		t.Fatal("successful login unexpectedly reset its rate-limit window")
	}
}

func TestInvalidLoginPayloadDoesNotConsumeCanonicalIdentifierLimit(t *testing.T) {
	var authenticationCalls int
	handler := NewHandler(authenticatorFunc(func(context.Context, string, string) (AuthenticatedUser, error) {
		authenticationCalls++
		return AuthenticatedUser{}, ErrInvalidCredentials
	}), rejectingSessionManager{}, CookieConfig{})
	handler.loginIPLimiter = ratelimit.NewMemory(10, time.Hour)
	handler.loginIDLimiter = ratelimit.NewMemory(1, time.Hour)

	invalid := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"email":" person@example.invalid ","password":"secret"}`))
	invalid.Header.Set("Content-Type", "application/json")
	invalidResponse := httptest.NewRecorder()
	handler.Login(invalidResponse, invalid)
	validResponse := httptest.NewRecorder()
	handler.Login(validResponse, loginRequestForTest(t, "person@example.invalid", "192.0.2.1:1000"))
	if invalidResponse.Code != http.StatusBadRequest || validResponse.Code != http.StatusUnauthorized || authenticationCalls != 1 {
		t.Fatal("invalid payload consumed or bypassed the canonical login limit")
	}
}

func concurrentLogins(t *testing.T, handler *Handler, count int, identity func(int) (string, string)) []int {
	t.Helper()
	statuses := make([]int, count)
	var group sync.WaitGroup
	start := make(chan struct{})
	for index := 0; index < count; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-start
			email, remoteAddr := identity(index)
			response := httptest.NewRecorder()
			handler.Login(response, loginRequestForTest(t, email, remoteAddr))
			statuses[index] = response.Code
		}(index)
	}
	close(start)
	group.Wait()
	return statuses
}

func assertLoginStatuses(t *testing.T, statuses []int, unauthorized, limited int) {
	t.Helper()
	counts := make(map[int]int)
	for _, status := range statuses {
		counts[status]++
	}
	if counts[http.StatusUnauthorized] != unauthorized || counts[http.StatusTooManyRequests] != limited || len(counts) != 2 && limited != 0 {
		t.Fatalf("unexpected status distribution: %#v", counts)
	}
	if limited == 0 && (len(counts) != 1 || counts[http.StatusUnauthorized] != unauthorized) {
		t.Fatalf("unexpected status distribution: %#v", counts)
	}
}

func loginRequestForTest(t *testing.T, email, remoteAddr string) *http.Request {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "password": "fictitious password"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = remoteAddr
	return request
}

type rejectingSessionManager struct{}

func (rejectingSessionManager) Create(context.Context, int64) (sessions.CreatedSession, error) {
	return sessions.CreatedSession{}, fmt.Errorf("unexpected session creation")
}
func (rejectingSessionManager) RevokeWithCSRF(context.Context, string, string) error { return nil }

type successfulSessionManager struct{}

func (successfulSessionManager) Create(context.Context, int64) (sessions.CreatedSession, error) {
	return sessions.CreatedSession{Token: "session", CSRFToken: "csrf", ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (successfulSessionManager) RevokeWithCSRF(context.Context, string, string) error { return nil }
