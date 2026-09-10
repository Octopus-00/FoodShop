package companies

import (
	"context"
	"errors"
	"testing"
)

type employeeCompanyReaderStub struct {
	items      []EmployeeCompany
	err        error
	employeeID int64
	calls      int
}

func (stub *employeeCompanyReaderStub) ListAccessibleEmployeeCompanies(_ context.Context, employeeID int64) ([]EmployeeCompany, error) {
	stub.calls++
	stub.employeeID = employeeID
	return stub.items, stub.err
}

func TestEmployeeCompaniesServiceAuthorizesOnlyEmployeeIndividual(t *testing.T) {
	for _, test := range []struct {
		name     string
		identity EmployeeShopIdentity
		allowed  bool
	}{
		{"employee", EmployeeShopIdentity{UserID: 42, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, true},
		{"individual", EmployeeShopIdentity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"}, false},
		{"company", EmployeeShopIdentity{UserID: 42, Role: "USER", CustomerType: "COMPANY"}, false},
		{"admin", EmployeeShopIdentity{UserID: 42, Role: "ADMIN", CustomerType: "INDIVIDUAL"}, false},
		{"wrong_type", EmployeeShopIdentity{UserID: 42, Role: "EMPLOYEE", CustomerType: "COMPANY"}, false},
		{"missing_id", EmployeeShopIdentity{Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &employeeCompanyReaderStub{items: []EmployeeCompany{}}
			items, err := NewEmployeeCompaniesService(repository).List(context.Background(), test.identity)
			if test.allowed {
				if err != nil || items == nil || repository.calls != 1 || repository.employeeID != test.identity.UserID {
					t.Fatalf("items=%v err=%v calls=%d id=%d", items, err, repository.calls, repository.employeeID)
				}
				return
			}
			if !errors.Is(err, ErrEmployeeCompaniesForbidden) || repository.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, repository.calls)
			}
		})
	}
}

func TestEmployeeCompaniesServiceWrapsRepositoryFailure(t *testing.T) {
	cause := errors.New("private database failure")
	_, err := NewEmployeeCompaniesService(&employeeCompanyReaderStub{err: cause}).List(
		context.Background(),
		EmployeeShopIdentity{UserID: 42, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"},
	)
	if !errors.Is(err, cause) || err.Error() == cause.Error() {
		t.Fatalf("erreur=%v", err)
	}
}
