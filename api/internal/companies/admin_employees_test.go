package companies

import (
	"context"
	"errors"
	"testing"
	"time"
)

type employeeAssociationRepositoryStub struct {
	items       []EmployeeAssociation
	result      EmployeeAssociation
	err         error
	listCalls   int
	createCalls int
	changeCalls int
	active      bool
	expected    time.Time
}

func (s *employeeAssociationRepositoryStub) ListCompanyEmployees(context.Context, int64) ([]EmployeeAssociation, error) {
	s.listCalls++
	return s.items, s.err
}
func (s *employeeAssociationRepositoryStub) CreateCompanyEmployee(context.Context, int64, int64) (EmployeeAssociation, error) {
	s.createCalls++
	return s.result, s.err
}
func (s *employeeAssociationRepositoryStub) SetCompanyEmployeeActive(_ context.Context, _, _ int64, expected time.Time, active bool) error {
	s.changeCalls++
	s.expected, s.active = expected, active
	return s.err
}

func TestEmployeeAssociationServiceAuthorizationAndValidation(t *testing.T) {
	for _, test := range []struct {
		name       string
		actor      AdminActor
		companyID  int64
		employeeID int64
		want       error
	}{
		{"admin", AdminActor{UserID: 1, Role: "ADMIN"}, 2, 3, nil},
		{"anonymous", AdminActor{}, 2, 3, ErrEmployeeAssociationForbidden},
		{"non_admin", AdminActor{UserID: 1, Role: "EMPLOYEE"}, 2, 3, ErrEmployeeAssociationForbidden},
		{"company_zero", AdminActor{UserID: 1, Role: "ADMIN"}, 0, 3, ErrEmployeeAssociationInvalid},
		{"employee_zero", AdminActor{UserID: 1, Role: "ADMIN"}, 2, 0, ErrEmployeeAssociationInvalid},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &employeeAssociationRepositoryStub{result: EmployeeAssociation{Employee: AssociatedEmployee{ID: 3}, Active: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}}
			service := NewEmployeeAssociationService(repository)
			_, err := service.Associate(context.Background(), test.actor, test.companyID, test.employeeID)
			if !errors.Is(err, test.want) || repository.createCalls != boolInt(test.want == nil) {
				t.Fatalf("err=%v calls=%d", err, repository.createCalls)
			}
		})
	}
}

func TestEmployeeAssociationServicePreservesControlledErrors(t *testing.T) {
	for _, expected := range []error{ErrCompanyNotFound, ErrEmployeeNotFound, ErrEmployeeAssociationInvalid, ErrAssociationAlreadyExists} {
		repository := &employeeAssociationRepositoryStub{err: expected}
		_, err := NewEmployeeAssociationService(repository).Associate(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, 2, 3)
		if !errors.Is(err, expected) {
			t.Fatalf("expected %v, got %v", expected, err)
		}
	}
}

func TestEmployeeAssociationServiceList(t *testing.T) {
	repository := &employeeAssociationRepositoryStub{items: []EmployeeAssociation{}}
	items, err := NewEmployeeAssociationService(repository).List(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, 2)
	if err != nil || items == nil || repository.listCalls != 1 {
		t.Fatalf("items=%v err=%v calls=%d", items, err, repository.listCalls)
	}
	if _, err = NewEmployeeAssociationService(repository).List(context.Background(), AdminActor{UserID: 1, Role: "USER"}, 2); !errors.Is(err, ErrEmployeeAssociationForbidden) {
		t.Fatal("non-admin list accepted")
	}
}

func TestEmployeeAssociationServiceTransitions(t *testing.T) {
	version := time.Now().UTC()
	for _, test := range []struct {
		name       string
		actor      AdminActor
		companyID  int64
		employeeID int64
		expected   time.Time
		active     bool
		want       error
		calls      int
	}{
		{"activate", AdminActor{UserID: 1, Role: "ADMIN"}, 2, 3, version, true, nil, 1},
		{"deactivate", AdminActor{UserID: 1, Role: "ADMIN"}, 2, 3, version, false, nil, 1},
		{"forbidden", AdminActor{UserID: 1, Role: "EMPLOYEE"}, 2, 3, version, true, ErrEmployeeAssociationForbidden, 0},
		{"invalid_company", AdminActor{UserID: 1, Role: "ADMIN"}, 0, 3, version, true, ErrEmployeeAssociationInvalid, 0},
		{"invalid_employee", AdminActor{UserID: 1, Role: "ADMIN"}, 2, 0, version, true, ErrEmployeeAssociationInvalid, 0},
		{"missing_version", AdminActor{UserID: 1, Role: "ADMIN"}, 2, 3, time.Time{}, true, ErrEmployeeAssociationInvalid, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &employeeAssociationRepositoryStub{}
			service := NewEmployeeAssociationService(repository)
			var err error
			if test.active {
				err = service.Activate(context.Background(), test.actor, test.companyID, test.employeeID, test.expected)
			} else {
				err = service.Deactivate(context.Background(), test.actor, test.companyID, test.employeeID, test.expected)
			}
			if !errors.Is(err, test.want) || repository.changeCalls != test.calls {
				t.Fatalf("err=%v calls=%d", err, repository.changeCalls)
			}
		})
	}
}

func TestEmployeeAssociationServicePreservesTransitionErrors(t *testing.T) {
	for _, expected := range []error{ErrEmployeeAssociationNotFound, ErrEmployeePermissionStale, ErrEmployeePermissionActive, ErrEmployeePermissionInactive} {
		repository := &employeeAssociationRepositoryStub{err: expected}
		err := NewEmployeeAssociationService(repository).Activate(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, 2, 3, time.Now())
		if !errors.Is(err, expected) {
			t.Fatalf("expected %v, got %v", expected, err)
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
