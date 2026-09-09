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
}

func (s *employeeAssociationRepositoryStub) ListCompanyEmployees(context.Context, int64) ([]EmployeeAssociation, error) {
	s.listCalls++
	return s.items, s.err
}
func (s *employeeAssociationRepositoryStub) CreateCompanyEmployee(context.Context, int64, int64) (EmployeeAssociation, error) {
	s.createCalls++
	return s.result, s.err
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

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
