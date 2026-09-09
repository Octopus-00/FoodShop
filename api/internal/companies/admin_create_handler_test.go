package companies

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

type companyCreatorStub struct {
	input  CreateInput
	actor  AdminActor
	result CreatedCompany
	err    error
	calls  int
}

func (s *companyCreatorStub) Create(_ context.Context, actor AdminActor, input CreateInput) (CreatedCompany, error) {
	s.calls++
	s.actor, s.input = actor, input
	return s.result, s.err
}

func TestCompanyCreateSafeExactResponse(t *testing.T) {
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	creator := &companyCreatorStub{result: CreatedCompany{ID: 9223372036854775807, Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse", Active: true, CreatedAt: now, UpdatedAt: now, MainAccount: CreatedMainAccount{ID: 9007199254740993, Email: "login@example.invalid", FirstName: "Alice", LastName: "Example", Active: true}}}
	handler := NewHandler(&readerStub{}).WithCreate(creator, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 9, Role: "ADMIN"}, true })
	request := httptest.NewRequest(http.MethodPost, "/admin/companies", strings.NewReader(validCompanyJSON()))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.Create(response, request)
	if response.Code != 201 || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Location") != "" || creator.calls != 1 {
		t.Fatal("create response")
	}
	var body map[string]any
	if json.Unmarshal(response.Body.Bytes(), &body) != nil || body["company"] == nil || !strings.Contains(response.Body.String(), `"id":"9007199254740993"`) {
		t.Fatal("exact bigint response")
	}
	lower := strings.ToLower(response.Body.String())
	for _, forbidden := range []string{"password", "password_hash", "session", "token", "cookie", "secret"} {
		if strings.Contains(lower, forbidden) {
			t.Fatal("sensitive response")
		}
	}
}

func TestCompanyCreateStrictJSONAndErrors(t *testing.T) {
	for _, test := range []struct {
		name, body, contentType string
		status                  int
	}{
		{"unknown", `{"main_account":{},"company":{},"company_number":"x"}`, "application/json", 400},
		{"nested_unknown", `{"main_account":{"role":"USER"},"company":{}}`, "application/json", 400},
		{"duplicate", `{"main_account":{},"main_account":{},"company":{}}`, "application/json", 400},
		{"nested_duplicate", `{"main_account":{"email":"a","email":"b"},"company":{}}`, "application/json", 400},
		{"multiple", validCompanyJSON() + `{}`, "application/json", 400},
		{"missing", `{}`, "application/json", 400},
		{"wrong_media", `{}`, "text/plain", 415},
		{"large", `{"padding":"` + strings.Repeat("x", maxCompanyCreateBody) + `"}`, "application/json", 413},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(&readerStub{}).WithCreate(&companyCreatorStub{}, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 1, Role: "ADMIN"}, true })
			request := httptest.NewRequest(http.MethodPost, "/admin/companies", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.Create(response, request)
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
		{ErrInvalidCompany, 400, "invalid_request"}, {ErrCompanyCreationForbidden, 403, "forbidden"},
		{ErrEmailAlreadyExists, 409, "email_already_exists"}, {ErrCustomerNumberAlreadyUsed, 409, "customer_number_already_exists"},
		{errors.New("private SQL"), 500, "internal_error"},
	} {
		creator := &companyCreatorStub{err: test.err}
		handler := NewHandler(&readerStub{}).WithCreate(creator, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 1, Role: "ADMIN"}, true })
		request := httptest.NewRequest(http.MethodPost, "/admin/companies", strings.NewReader(validCompanyJSON()))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.Create(response, request)
		if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || strings.Contains(response.Body.String(), "private") {
			t.Fatal("service error mapping")
		}
	}
}

func validCompanyJSON() string {
	return `{"main_account":{"customer_number":null,"email":"Login@Example.INVALID","password":"fictitious password","first_name":"Alice","last_name":"Example","phone":null},"company":{"name":"Company","email":null,"phone":null,"address":"Rue","postal_code":"1000","locality":"Lausanne","country":"Suisse"}}`
}
