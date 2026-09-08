package users

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type adminCreatorStub struct {
	input  AdminCreateInput
	actor  AdminCreateActor
	result AdminCreatedUser
	err    error
	calls  int
}

func (s *adminCreatorStub) Create(_ context.Context, actor AdminCreateActor, input AdminCreateInput) (AdminCreatedUser, error) {
	s.calls++
	s.actor, s.input = actor, input
	return s.result, s.err
}

func TestAdminUserCreateSafeResponse(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	phone := "+41 00 000 00 00"
	creator := &adminCreatorStub{result: AdminCreatedUser{ID: 9223372036854775807, Email: "client@example.invalid", FirstName: "Alice", LastName: "Exemple", Phone: &phone, CustomerType: CustomerIndividual, Role: RoleUser, Active: true, CreatedAt: now, UpdatedAt: now}}
	handler := NewAdminHandler(&adminReaderStub{}).WithCreate(creator, func(context.Context) (AdminCreateActor, bool) {
		return AdminCreateActor{UserID: 9, Role: RoleAdmin}, true
	})
	request := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(validAdminCreateJSON()))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.Create(response, request)
	if response.Code != http.StatusCreated || response.Header().Get("Cache-Control") != "no-store" || creator.calls != 1 {
		t.Fatal("create response")
	}
	if creator.actor.UserID != 9 || creator.input.Password == "" || creator.input.Email != "Client@Example.INVALID" {
		t.Fatal("create input mapping")
	}
	var body map[string]interface{}
	if json.Unmarshal(response.Body.Bytes(), &body) != nil || body["user"] == nil {
		t.Fatal("invalid response JSON")
	}
	text := strings.ToLower(response.Body.String())
	for _, forbidden := range []string{"password", "password_hash", "session", "secret", "token", "cookie", "internal"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("sensitive response key: %s", forbidden)
		}
	}
	if !strings.Contains(text, `"id":"9223372036854775807"`) || !strings.Contains(text, `"email":"client@example.invalid"`) {
		t.Fatal("safe projection mismatch")
	}
}

func TestAdminUserCreateStrictHTTP(t *testing.T) {
	for _, test := range []struct {
		name, body, contentType string
		status                  int
	}{
		{"unknown", `{"role":"USER","unknown":1}`, "application/json", 400},
		{"duplicate", `{"role":"USER","role":"ADMIN"}`, "application/json", 400},
		{"multiple", validAdminCreateJSON() + `{}`, "application/json", 400},
		{"wrong_type", `{"role":1}`, "application/json", 400},
		{"missing_required", `{}`, "application/json", 400},
		{"wrong_media", `{}`, "text/plain", 415},
		{"too_large", `{"padding":"` + strings.Repeat("x", maxAdminUserCreateBody) + `"}`, "application/json", 413},
	} {
		t.Run(test.name, func(t *testing.T) {
			creator := &adminCreatorStub{err: ErrInvalidAdminUser}
			handler := NewAdminHandler(&adminReaderStub{}).WithCreate(creator, func(context.Context) (AdminCreateActor, bool) {
				return AdminCreateActor{UserID: 1, Role: RoleAdmin}, true
			})
			request := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.Create(response, request)
			if response.Code != test.status || strings.Contains(response.Body.String(), "SQL") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestAdminUserCreateMapsServiceErrors(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrInvalidAdminUser, 400, "invalid_request"},
		{ErrAdminUserForbidden, 403, "forbidden"},
		{ErrEmailAlreadyExists, 409, "email_already_exists"},
		{ErrCustomerNumberAlreadyExists, 409, "customer_number_already_exists"},
		{errors.New("private SQL detail"), 500, "internal_error"},
	} {
		creator := &adminCreatorStub{err: test.err}
		handler := NewAdminHandler(&adminReaderStub{}).WithCreate(creator, func(context.Context) (AdminCreateActor, bool) {
			return AdminCreateActor{UserID: 1, Role: RoleAdmin}, true
		})
		request := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(validAdminCreateJSON()))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.Create(response, request)
		if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || strings.Contains(response.Body.String(), "private") {
			t.Fatal("service error mapping")
		}
	}
}

func validAdminCreateJSON() string {
	return `{"role":"USER","customer_type":"INDIVIDUAL","customer_number":null,"email":"Client@Example.INVALID","password":"fictitious initial password","first_name":"Alice","last_name":"Exemple","phone":null,"address":"Rue Exemple 1","postal_code":"1000","locality":"Lausanne","country":"Suisse"}`
}
