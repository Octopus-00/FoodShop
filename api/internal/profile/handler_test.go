package profile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
)

type processorStub struct {
	identity Identity
	value    Profile
	err      error
}

func (p *processorStub) Get(_ context.Context, identity Identity) (Profile, error) {
	p.identity = identity
	return p.value, p.err
}

func TestHandlerReturnsExactSafeProfileDTO(t *testing.T) {
	customerNumber, address := "C-42", "Rue 1"
	processor := &processorStub{value: Profile{
		CustomerNumber: &customerNumber, FirstName: "Ada", LastName: "Lovelace",
		Email: "Ada@Example.invalid", Phone: nil, Address: &address,
		PostalCode: nil, Locality: nil, Country: nil,
	}}
	request := requestWithIdentity(sessions.Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"})
	response := httptest.NewRecorder()
	NewHandler(processor).Get(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d cache=%q", response.Code, response.Header().Get("Cache-Control"))
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"customer_number", "first_name", "last_name", "email", "phone", "address", "postal_code", "locality", "country"}
	if len(body) != len(wantKeys) {
		t.Fatalf("unexpected JSON keys: %#v", body)
	}
	for _, key := range wantKeys {
		if _, ok := body[key]; !ok {
			t.Fatalf("missing key %q", key)
		}
	}
	if body["phone"] != nil || body["postal_code"] != nil || body["email"] != "Ada@Example.invalid" {
		t.Fatalf("unexpected body: %#v", body)
	}
	for _, forbidden := range []string{"password", "active", "role", "customer_type", "created_at", "updated_at", "session", "token", "csrf", "id"} {
		if _, present := body[forbidden]; present {
			t.Fatalf("forbidden key %q", forbidden)
		}
	}
	if processor.identity != (Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"}) {
		t.Fatalf("identity=%#v", processor.identity)
	}
}

func TestHandlerControlledErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"forbidden", ErrForbidden, 403, "forbidden"},
		{"not_found", ErrNotFound, 404, "not_found"},
		{"technical", errors.New("PRIVATE SQL"), 500, "internal_error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			NewHandler(&processorStub{err: test.err}).Get(response, requestWithIdentity(sessions.Identity{UserID: 1, Role: "USER", CustomerType: "INDIVIDUAL"}))
			if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || strings.Contains(response.Body.String(), "PRIVATE") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestHandlerRejectsQueryAndMissingIdentity(t *testing.T) {
	response := httptest.NewRecorder()
	NewHandler(&processorStub{}).Get(response, httptest.NewRequest("GET", "/profile?user_id=42", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("query status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	NewHandler(&processorStub{}).Get(response, httptest.NewRequest("GET", "/profile", nil))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("missing identity status=%d", response.Code)
	}
}

func requestWithIdentity(identity sessions.Identity) *http.Request {
	request := httptest.NewRequest("GET", "/profile", nil)
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { request = r })
	auth.RequireAuthentication(profileSessionValidator{identity: identity}, auth.CookieConfig{LocalHTTP: true})(next).
		ServeHTTP(httptest.NewRecorder(), withSessionCookie(request))
	return request
}

type profileSessionValidator struct{ identity sessions.Identity }

func (v profileSessionValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return v.identity, nil
}

func withSessionCookie(request *http.Request) *http.Request {
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "fixture-session"})
	return request
}
