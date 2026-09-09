package companies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type employeeAssociationManagerStub struct {
	items          []EmployeeAssociation
	result         EmployeeAssociation
	err            error
	lists, creates int
	changes        int
	active         bool
	expected       time.Time
	companyID      int64
	employeeID     int64
}

func (s *employeeAssociationManagerStub) List(_ context.Context, _ AdminActor, companyID int64) ([]EmployeeAssociation, error) {
	s.lists++
	s.companyID = companyID
	return s.items, s.err
}
func (s *employeeAssociationManagerStub) Associate(_ context.Context, _ AdminActor, companyID, employeeID int64) (EmployeeAssociation, error) {
	s.creates++
	s.companyID, s.employeeID = companyID, employeeID
	return s.result, s.err
}
func (s *employeeAssociationManagerStub) Deactivate(_ context.Context, _ AdminActor, companyID, employeeID int64, expected time.Time) error {
	s.changes++
	s.companyID, s.employeeID, s.expected, s.active = companyID, employeeID, expected, false
	return s.err
}
func (s *employeeAssociationManagerStub) Activate(_ context.Context, _ AdminActor, companyID, employeeID int64, expected time.Time) error {
	s.changes++
	s.companyID, s.employeeID, s.expected, s.active = companyID, employeeID, expected, true
	return s.err
}

func employeeHandler(manager EmployeeAssociationManager) *Handler {
	return NewHandler(nil).WithDetailUpdate(nil, func(context.Context) (AdminActor, bool) {
		return AdminActor{UserID: 1, Role: "ADMIN"}, true
	}).WithEmployees(manager)
}

func TestListEmployeesHTTPProjectionAndErrors(t *testing.T) {
	now := time.Date(2026, 9, 9, 12, 0, 0, 123456000, time.UTC)
	manager := &employeeAssociationManagerStub{items: []EmployeeAssociation{{Employee: AssociatedEmployee{ID: 9007199254740993, FirstName: "Alice", LastName: "Employee", Email: "employee@example.invalid", Active: false}, Active: true, CreatedAt: now, UpdatedAt: now}}}
	request := httptest.NewRequest(http.MethodGet, "/admin/companies/2/employees", nil)
	request.SetPathValue("companyId", "2")
	response := httptest.NewRecorder()
	employeeHandler(manager).ListEmployees(response, request)
	if response.Code != 200 || manager.lists != 1 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d calls=%d", response.Code, manager.lists)
	}
	body := response.Body.String()
	for _, expected := range []string{`"id":"9007199254740993"`, `"active":false`, `"active":true`, `"employee@example.invalid"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %s in %s", expected, body)
		}
	}
	for _, forbidden := range []string{"password", "session", "token"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("sensitive field %s", forbidden)
		}
	}

	manager.err = ErrCompanyNotFound
	response = httptest.NewRecorder()
	employeeHandler(manager).ListEmployees(response, request)
	if response.Code != 404 || !strings.Contains(response.Body.String(), "not_found") {
		t.Fatal("missing company not mapped")
	}
}

func TestAssociateEmployeeStrictHTTP(t *testing.T) {
	now := time.Now()
	validResult := EmployeeAssociation{Employee: AssociatedEmployee{ID: 3, FirstName: "A", LastName: "B", Email: "a@example.invalid", Active: true}, Active: true, CreatedAt: now, UpdatedAt: now}
	for _, test := range []struct {
		name, companyID, body, contentType string
		status, calls                      int
	}{
		{"valid", "2", `{"employee_user_id":"3"}`, "application/json", 201, 1},
		{"bigint", "9223372036854775807", `{"employee_user_id":"9007199254740993"}`, "application/json", 201, 1},
		{"company_leading_zero", "02", `{"employee_user_id":"3"}`, "application/json", 400, 0},
		{"employee_leading_zero", "2", `{"employee_user_id":"03"}`, "application/json", 400, 0},
		{"employee_zero", "2", `{"employee_user_id":"0"}`, "application/json", 400, 0},
		{"employee_overflow", "2", `{"employee_user_id":"9223372036854775808"}`, "application/json", 400, 0},
		{"company_overflow", "9223372036854775808", `{"employee_user_id":"3"}`, "application/json", 400, 0},
		{"employee_number", "2", `{"employee_user_id":3}`, "application/json", 400, 0},
		{"missing", "2", `{}`, "application/json", 400, 0},
		{"null", "2", `{"employee_user_id":null}`, "application/json", 400, 0},
		{"unknown", "2", `{"employee_user_id":"3","active":true}`, "application/json", 400, 0},
		{"duplicate", "2", `{"employee_user_id":"3","employee_user_id":"4"}`, "application/json", 400, 0},
		{"multiple", "2", `{"employee_user_id":"3"}{}`, "application/json", 400, 0},
		{"content_type", "2", `{"employee_user_id":"3"}`, "text/plain", 415, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := &employeeAssociationManagerStub{result: validResult}
			request := httptest.NewRequest(http.MethodPost, "/admin/companies/2/employees", strings.NewReader(test.body))
			request.SetPathValue("companyId", test.companyID)
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			employeeHandler(manager).AssociateEmployee(response, request)
			if response.Code != test.status || manager.creates != test.calls || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, manager.creates, response.Body.String())
			}
		})
	}
}

func TestAssociateEmployeeRejectsOversizedBody(t *testing.T) {
	manager := &employeeAssociationManagerStub{}
	request := httptest.NewRequest(http.MethodPost, "/admin/companies/2/employees", strings.NewReader(`{"employee_user_id":"3","padding":"`+strings.Repeat("x", maxCompanyCreateBody)+`"}`))
	request.SetPathValue("companyId", "2")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	employeeHandler(manager).AssociateEmployee(response, request)
	if response.Code != http.StatusRequestEntityTooLarge || manager.creates != 0 {
		t.Fatalf("status=%d calls=%d", response.Code, manager.creates)
	}
}

func TestAssociateEmployeeControlledErrors(t *testing.T) {
	for expected, status := range map[error]int{ErrEmployeeAssociationInvalid: 400, ErrEmployeeNotFound: 404, ErrCompanyNotFound: 404, ErrAssociationAlreadyExists: 409, context.DeadlineExceeded: 500} {
		manager := &employeeAssociationManagerStub{err: expected}
		request := httptest.NewRequest(http.MethodPost, "/admin/companies/2/employees", strings.NewReader(`{"employee_user_id":"3"}`))
		request.SetPathValue("companyId", "2")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		employeeHandler(manager).AssociateEmployee(response, request)
		if response.Code != status {
			t.Fatalf("err=%v status=%d", expected, response.Code)
		}
	}
}

func TestEmployeePermissionTransitionHTTP(t *testing.T) {
	version := "2026-09-09T12:00:00.123456Z"
	for _, test := range []struct {
		name, companyID, employeeID, body, contentType string
		active                                         bool
		status, calls                                  int
	}{
		{"deactivate", "2", "3", `{"expected_updated_at":"` + version + `"}`, "application/json", false, 204, 1},
		{"activate", "2", "3", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 204, 1},
		{"company_leading_zero", "02", "3", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"company_zero", "0", "3", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"company_negative", "-1", "3", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"company_alpha", "abc", "3", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"employee_leading_zero", "2", "03", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"employee_zero", "2", "0", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"employee_negative", "2", "-1", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"employee_alpha", "2", "abc", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"employee_overflow", "2", "9223372036854775808", `{"expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"missing", "2", "3", `{}`, "application/json", true, 400, 0},
		{"null", "2", "3", `{"expected_updated_at":null}`, "application/json", true, 400, 0},
		{"wrong_type", "2", "3", `{"expected_updated_at":3}`, "application/json", true, 400, 0},
		{"unknown", "2", "3", `{"expected_updated_at":"` + version + `","active":true}`, "application/json", true, 400, 0},
		{"duplicate", "2", "3", `{"expected_updated_at":"` + version + `","expected_updated_at":"` + version + `"}`, "application/json", true, 400, 0},
		{"multiple", "2", "3", `{"expected_updated_at":"` + version + `"}{}`, "application/json", true, 400, 0},
		{"invalid_time", "2", "3", `{"expected_updated_at":"invalid"}`, "application/json", true, 400, 0},
		{"content_type", "2", "3", `{"expected_updated_at":"` + version + `"}`, "text/plain", true, 415, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := &employeeAssociationManagerStub{}
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			request.SetPathValue("companyId", test.companyID)
			request.SetPathValue("employeeUserId", test.employeeID)
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			if test.active {
				employeeHandler(manager).ActivateEmployee(response, request)
			} else {
				employeeHandler(manager).DeactivateEmployee(response, request)
			}
			if response.Code != test.status || manager.changes != test.calls || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, manager.changes, response.Body.String())
			}
			if test.status == 204 && (response.Body.Len() != 0 || manager.active != test.active || manager.companyID != 2 || manager.employeeID != 3 || manager.expected.Format(time.RFC3339Nano) != version) {
				t.Fatal("transition contract mismatch")
			}
		})
	}
}

func TestEmployeePermissionTransitionRejectsOversizedBody(t *testing.T) {
	manager := &employeeAssociationManagerStub{}
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"expected_updated_at":"2026-09-09T12:00:00Z","padding":"`+strings.Repeat("x", maxCompanyCreateBody)+`"}`))
	request.SetPathValue("companyId", "2")
	request.SetPathValue("employeeUserId", "3")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	employeeHandler(manager).ActivateEmployee(response, request)
	if response.Code != http.StatusRequestEntityTooLarge || manager.changes != 0 {
		t.Fatalf("status=%d calls=%d", response.Code, manager.changes)
	}
}

func TestEmployeePermissionTransitionErrors(t *testing.T) {
	for expected, fragment := range map[error]string{
		ErrEmployeeAssociationNotFound: `"not_found"`,
		ErrEmployeePermissionStale:     `"stale_employee_permission"`,
		ErrEmployeePermissionActive:    `"already_active"`,
		ErrEmployeePermissionInactive:  `"already_inactive"`,
		context.DeadlineExceeded:       `"internal_error"`,
	} {
		manager := &employeeAssociationManagerStub{err: expected}
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"expected_updated_at":"2026-09-09T12:00:00Z"}`))
		request.SetPathValue("companyId", "2")
		request.SetPathValue("employeeUserId", "3")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		employeeHandler(manager).ActivateEmployee(response, request)
		if !strings.Contains(response.Body.String(), fragment) {
			t.Fatalf("err=%v body=%s", expected, response.Body.String())
		}
	}
}
