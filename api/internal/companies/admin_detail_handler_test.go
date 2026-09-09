package companies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type detailUpdaterStub struct {
	result        CreatedCompany
	err           error
	gets, updates int
	id            int64
	input         UpdateInput
}

func (s *detailUpdaterStub) Get(_ context.Context, _ AdminActor, id int64) (CreatedCompany, error) {
	s.gets++
	s.id = id
	return s.result, s.err
}
func (s *detailUpdaterStub) Update(_ context.Context, _ AdminActor, id int64, input UpdateInput) (CreatedCompany, error) {
	s.updates++
	s.id, s.input = id, input
	return s.result, s.err
}

func detailFixture() CreatedCompany {
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	return CreatedCompany{ID: 9007199254740993, Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse", Active: true, CreatedAt: now, UpdatedAt: now,
		MainAccount: CreatedMainAccount{ID: 9223372036854775807, Email: "login@example.invalid", FirstName: "Alice", LastName: "Example", Active: true}}
}

func TestCompanyDetailGetSafeResponseAndCanonicalID(t *testing.T) {
	for _, raw := range []string{"01", "0", "-1", "abc", "9223372036854775808"} {
		handler := NewHandler(&readerStub{}).WithDetailUpdate(&detailUpdaterStub{}, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 1, Role: "ADMIN"}, true })
		request := httptest.NewRequest(http.MethodGet, "/admin/companies/"+raw, nil)
		request.SetPathValue("id", raw)
		response := httptest.NewRecorder()
		handler.Get(response, request)
		if response.Code != 400 {
			t.Fatalf("id=%s status=%d", raw, response.Code)
		}
	}
	stub := &detailUpdaterStub{result: detailFixture()}
	handler := NewHandler(&readerStub{}).WithDetailUpdate(stub, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 1, Role: "ADMIN"}, true })
	request := httptest.NewRequest(http.MethodGet, "/admin/companies/9007199254740993", nil)
	request.SetPathValue("id", "9007199254740993")
	response := httptest.NewRecorder()
	handler.Get(response, request)
	body := response.Body.String()
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, `"id":"9007199254740993"`) || !strings.Contains(body, `"id":"9223372036854775807"`) {
		t.Fatal("detail response")
	}
	for _, forbidden := range []string{"password", "password_hash", "session", "token", "cookie", `"role"`, "customer_type", `"address":null`} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Fatalf("sensitive response contains %s", forbidden)
		}
	}
}

func TestCompanyUpdateStrictJSON(t *testing.T) {
	valid := `{"name":"Company","email":null,"phone":null,"address":"Rue","postal_code":"1000","locality":"Lausanne","country":"Suisse","expected_updated_at":"2026-09-09T12:00:00Z"}`
	for _, test := range []struct {
		name, body, contentType string
		status                  int
	}{
		{"valid", valid, "application/json", 200},
		{"missing", `{"name":"Company"}`, "application/json", 400},
		{"forbidden", strings.Replace(valid, `"name":`, `"active":true,"name":`, 1), "application/json", 400},
		{"main_account", strings.Replace(valid, `"name":`, `"main_account_user_id":"1","name":`, 1), "application/json", 400},
		{"company_number", strings.Replace(valid, `"name":`, `"company_number":"x","name":`, 1), "application/json", 400},
		{"duplicate", strings.Replace(valid, `"name":"Company"`, `"name":"A","name":"B"`, 1), "application/json", 400},
		{"multiple", valid + `{}`, "application/json", 400},
		{"wrong_type", strings.Replace(valid, `"name":"Company"`, `"name":1`, 1), "application/json", 400},
		{"wrong_media", valid, "text/plain", 415},
		{"large", `{"padding":"` + strings.Repeat("x", maxCompanyCreateBody) + `"}`, "application/json", 413},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := &detailUpdaterStub{result: detailFixture()}
			handler := NewHandler(&readerStub{}).WithDetailUpdate(stub, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 1, Role: "ADMIN"}, true })
			request := httptest.NewRequest(http.MethodPut, "/admin/companies/1", strings.NewReader(test.body))
			request.SetPathValue("id", "1")
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.Update(response, request)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestCompanyDetailMapsNotFoundAndStale(t *testing.T) {
	for _, test := range []struct {
		err    error
		method string
		status int
		code   string
	}{{ErrCompanyNotFound, "GET", 404, "not_found"}, {ErrCompanyStale, "PUT", 409, "stale_company"}} {
		stub := &detailUpdaterStub{err: test.err}
		handler := NewHandler(&readerStub{}).WithDetailUpdate(stub, func(context.Context) (AdminActor, bool) { return AdminActor{UserID: 1, Role: "ADMIN"}, true })
		request := httptest.NewRequest(test.method, "/admin/companies/1", nil)
		request.SetPathValue("id", "1")
		if test.method == "PUT" {
			request = httptest.NewRequest(http.MethodPut, "/admin/companies/1", strings.NewReader(`{"name":"Company","email":null,"phone":null,"address":"Rue","postal_code":"1","locality":"L","country":"C","expected_updated_at":"2026-09-09T12:00:00Z"}`))
			request.SetPathValue("id", "1")
			request.Header.Set("Content-Type", "application/json")
		}
		response := httptest.NewRecorder()
		if test.method == "GET" {
			handler.Get(response, request)
		} else {
			handler.Update(response, request)
		}
		if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) {
			t.Fatal("error mapping")
		}
	}
}
