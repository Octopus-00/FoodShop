package companies

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type activationServiceStub struct {
	calls    int
	active   bool
	id       int64
	expected time.Time
	err      error
}

func (s *activationServiceStub) Deactivate(_ context.Context, _ AdminActor, id int64, expected time.Time) error {
	s.calls++
	s.active = false
	s.id, s.expected = id, expected
	return s.err
}

func (s *activationServiceStub) Activate(_ context.Context, _ AdminActor, id int64, expected time.Time) error {
	s.calls++
	s.active = true
	s.id, s.expected = id, expected
	return s.err
}

func TestCompanyActivationHandlerStrictRequestAndSuccess(t *testing.T) {
	valid := `{"expected_updated_at":"2026-09-09T12:00:00.123456Z"}`
	for _, test := range []struct {
		name, id, body, contentType string
		status, calls               int
	}{
		{"deactivate", "42", valid, "application/json", 204, 1},
		{"noncanonical", "01", valid, "application/json", 400, 0},
		{"unknown", "42", `{"expected_updated_at":"2026-09-09T12:00:00Z","active":false}`, "application/json", 400, 0},
		{"duplicate", "42", `{"expected_updated_at":"2026-09-09T12:00:00Z","expected_updated_at":"2026-09-09T12:00:01Z"}`, "application/json", 400, 0},
		{"missing", "42", `{}`, "application/json", 400, 0},
		{"wrong_type", "42", `{"expected_updated_at":1}`, "application/json", 400, 0},
		{"multiple", "42", valid + `{}`, "application/json", 400, 0},
		{"media", "42", valid, "text/plain", 415, 0},
		{"large", "42", `{"padding":"` + strings.Repeat("x", maxCompanyCreateBody) + `"}`, "application/json", 413, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &activationServiceStub{}
			handler := NewHandler(&readerStub{}).WithDetailUpdate(&detailUpdaterStub{}, testCompanyIdentity).WithActivation(service)
			request := httptest.NewRequest(http.MethodPost, "/admin/companies/"+test.id+"/deactivate", strings.NewReader(test.body))
			request.SetPathValue("id", test.id)
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.Deactivate(response, request)
			if response.Code != test.status || service.calls != test.calls {
				t.Fatalf("status=%d calls=%d", response.Code, service.calls)
			}
			if test.status == 204 && (response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store") {
				t.Fatal("invalid no-content response")
			}
		})
	}
}

func TestCompanyActivationHandlerControlledErrors(t *testing.T) {
	for _, test := range []struct {
		err    error
		code   string
		status int
	}{
		{ErrCompanyNotFound, "not_found", 404},
		{ErrCompanyStale, "stale_company", 409},
		{ErrCompanyAlreadyActive, "already_active", 409},
		{ErrCompanyAlreadyInactive, "already_inactive", 409},
		{errors.New("database unavailable"), "internal_error", 500},
	} {
		service := &activationServiceStub{err: test.err}
		handler := NewHandler(&readerStub{}).WithDetailUpdate(&detailUpdaterStub{}, testCompanyIdentity).WithActivation(service)
		request := httptest.NewRequest(http.MethodPost, "/admin/companies/42/activate", strings.NewReader(`{"expected_updated_at":"2026-09-09T12:00:00Z"}`))
		request.SetPathValue("id", "42")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.Activate(response, request)
		if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) {
			t.Fatalf("err=%v status=%d body=%s", test.err, response.Code, response.Body.String())
		}
	}
}

func testCompanyIdentity(context.Context) (AdminActor, bool) {
	return AdminActor{UserID: 1, Role: "ADMIN"}, true
}
