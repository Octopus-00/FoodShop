package users

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type adminDetailServiceStub struct {
	user        AdminCreatedUser
	err         error
	getCalls    int
	putCalls    int
	update      AdminUpdateInput
	requestedID int64
}

func (s *adminDetailServiceStub) Get(_ context.Context, _ AdminCreateActor, id int64) (AdminCreatedUser, error) {
	s.getCalls++
	s.requestedID = id
	return s.user, s.err
}
func (s *adminDetailServiceStub) Update(_ context.Context, _ AdminCreateActor, id int64, input AdminUpdateInput) (AdminCreatedUser, error) {
	s.putCalls++
	s.requestedID, s.update = id, input
	return s.user, s.err
}

func TestAdminUserDetailCanonicalIDsAndSafeResponse(t *testing.T) {
	service := &adminDetailServiceStub{user: adminDetailTestUser()}
	handler := NewAdminHandler(&adminReaderStub{}).WithDetailUpdate(service, testAdminIdentity)
	for _, id := range []string{"01", "0", "-1", "abc", "9223372036854775808"} {
		request := httptest.NewRequest(http.MethodGet, "/admin/users/"+id, nil)
		request.SetPathValue("id", id)
		response := httptest.NewRecorder()
		handler.Get(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid id %s accepted", id)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/admin/users/9223372036854775807", nil)
	request.SetPathValue("id", "9223372036854775807")
	response := httptest.NewRecorder()
	handler.Get(response, request)
	text := strings.ToLower(response.Body.String())
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || service.requestedID != 9223372036854775807 {
		t.Fatal("valid detail response failed")
	}
	if !strings.Contains(text, `"password_set":false`) || !strings.Contains(text, `"invitation_status":"none"`) {
		t.Fatal("credential status missing")
	}
	for _, forbidden := range []string{"password_hash", "session", "token_hash", "cookie", "secret"} {
		if strings.Contains(text, forbidden) {
			t.Fatal("sensitive detail response")
		}
	}
}

func TestAdminUserUpdateStrictJSONAndErrors(t *testing.T) {
	for _, test := range []struct {
		name, body, contentType string
		status                  int
	}{
		{"valid", validAdminUpdateJSON(), "application/json", 200},
		{"unknown", strings.Replace(validAdminUpdateJSON(), `}`, `,"role":"ADMIN"}`, 1), "application/json", 400},
		{"duplicate", strings.Replace(validAdminUpdateJSON(), `"email":`, `"email":"first@example.invalid","email":`, 1), "application/json", 400},
		{"multiple", validAdminUpdateJSON() + `{}`, "application/json", 400},
		{"missing", strings.Replace(validAdminUpdateJSON(), `"phone":null,`, ``, 1), "application/json", 400},
		{"wrong_type", strings.Replace(validAdminUpdateJSON(), `"email":"user@example.invalid"`, `"email":1`, 1), "application/json", 400},
		{"wrong_media", validAdminUpdateJSON(), "text/plain", 415},
		{"too_large", `{"padding":"` + strings.Repeat("x", maxAdminUserCreateBody) + `"}`, "application/json", 413},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &adminDetailServiceStub{user: adminDetailTestUser()}
			handler := NewAdminHandler(&adminReaderStub{}).WithDetailUpdate(service, testAdminIdentity)
			request := httptest.NewRequest(http.MethodPut, "/admin/users/9", strings.NewReader(test.body))
			request.SetPathValue("id", "9")
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.Update(response, request)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}

	for _, test := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrAdminUserNotFound, 404, "not_found"}, {ErrAdminUserStale, 409, "stale_user"},
		{ErrEmailAlreadyExists, 409, "email_already_exists"},
		{ErrCustomerNumberAlreadyExists, 409, "customer_number_already_exists"},
		{errors.New("PRIVATE SQL"), 500, "internal_error"},
	} {
		service := &adminDetailServiceStub{err: test.err}
		handler := NewAdminHandler(&adminReaderStub{}).WithDetailUpdate(service, testAdminIdentity)
		request := httptest.NewRequest(http.MethodPut, "/admin/users/9", strings.NewReader(validAdminUpdateJSON()))
		request.SetPathValue("id", "9")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.Update(response, request)
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) || strings.Contains(response.Body.String(), "PRIVATE") {
			t.Fatal("controlled update error mapping failed")
		}
	}
}

func testAdminIdentity(context.Context) (AdminCreateActor, bool) {
	return AdminCreateActor{UserID: 1, Role: RoleAdmin}, true
}

func adminDetailTestUser() AdminCreatedUser {
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	return AdminCreatedUser{ID: 9223372036854775807, Email: "user@example.invalid", FirstName: "Alice", LastName: "Exemple", CustomerType: CustomerIndividual, Role: RoleUser, Active: true, CreatedAt: now, UpdatedAt: now, InvitationStatus: "NONE"}
}

func validAdminUpdateJSON() string {
	return `{"customer_number":null,"email":"user@example.invalid","first_name":"Alice","last_name":"Exemple","phone":null,"address":"Rue 1","postal_code":"1000","locality":"Lausanne","country":"Suisse","expected_updated_at":"2026-09-09T12:00:00Z"}`
}
