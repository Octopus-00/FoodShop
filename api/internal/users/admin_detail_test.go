package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type adminDetailRepositoryStub struct {
	current AdminCreatedUser
	updated AdminCreatedUser
	getErr  error
	putErr  error
	params  AdminUpdateParams
	gets    int
	puts    int
}

func (s *adminDetailRepositoryStub) GetAdminUserByID(context.Context, int64) (AdminCreatedUser, error) {
	s.gets++
	return s.current, s.getErr
}
func (s *adminDetailRepositoryStub) UpdateAdminUser(_ context.Context, _ int64, params AdminUpdateParams) (AdminCreatedUser, error) {
	s.puts++
	s.params = params
	return s.updated, s.putErr
}

func TestAdminDetailServiceAuthorizationAndGet(t *testing.T) {
	repository := &adminDetailRepositoryStub{current: AdminCreatedUser{ID: 9}}
	service := NewAdminDetailService(repository)
	if _, err := service.Get(context.Background(), AdminCreateActor{UserID: 1, Role: RoleUser}, 9); !errors.Is(err, ErrAdminUserForbidden) || repository.gets != 0 {
		t.Fatal("non-admin detail access accepted")
	}
	if user, err := service.Get(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, 9); err != nil || user.ID != 9 || repository.gets != 1 {
		t.Fatal("admin detail access rejected")
	}
}

func TestAdminDetailServiceUpdateNormalizesByStoredProfile(t *testing.T) {
	version := time.Now().UTC()
	for _, test := range []struct {
		name, role, customerType string
		requireAddress           bool
	}{
		{"individual", RoleUser, CustomerIndividual, true},
		{"company", RoleUser, CustomerCompany, false},
		{"employee", RoleEmployee, CustomerIndividual, false},
		{"admin", RoleAdmin, CustomerIndividual, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &adminDetailRepositoryStub{current: AdminCreatedUser{ID: 9, Role: test.role, CustomerType: test.customerType}, updated: AdminCreatedUser{ID: 9}}
			phone := "   "
			input := AdminUpdateInput{Email: "User@Example.INVALID", FirstName: " Alice ", LastName: " Exemple ", Phone: &phone, ExpectedUpdatedAt: version}
			if test.requireAddress {
				address, postal, locality, country := " Rue 1 ", " 1000 ", " Lausanne ", " Suisse "
				input.Address, input.PostalCode, input.Locality, input.Country = &address, &postal, &locality, &country
			}
			_, err := NewAdminDetailService(repository).Update(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, 9, input)
			if err != nil || repository.puts != 1 || repository.params.Email != "user@example.invalid" || repository.params.FirstName != "Alice" || repository.params.Phone != nil || !repository.params.ExpectedUpdatedAt.Equal(version) {
				t.Fatal("update normalization failed")
			}
		})
	}
}

func TestAdminDetailServiceUpdateValidationAndConflicts(t *testing.T) {
	version := time.Now().UTC()
	base := AdminUpdateInput{Email: "user@example.invalid", FirstName: "Alice", LastName: "Exemple", ExpectedUpdatedAt: version}
	for _, edit := range []func(*AdminUpdateInput){
		func(input *AdminUpdateInput) { input.Email = " user@example.invalid" },
		func(input *AdminUpdateInput) { input.FirstName = " " },
		func(input *AdminUpdateInput) { input.LastName = strings.Repeat("x", 101) },
		func(input *AdminUpdateInput) { value := " "; input.CustomerNumber = &value },
		func(input *AdminUpdateInput) { input.Address = nil },
	} {
		input := base
		address, postal, locality, country := "Rue", "1000", "Lausanne", "Suisse"
		input.Address, input.PostalCode, input.Locality, input.Country = &address, &postal, &locality, &country
		edit(&input)
		repository := &adminDetailRepositoryStub{current: AdminCreatedUser{Role: RoleUser, CustomerType: CustomerIndividual}}
		if _, err := NewAdminDetailService(repository).Update(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, 9, input); !errors.Is(err, ErrInvalidAdminUser) || repository.puts != 0 {
			t.Fatal("invalid update reached repository")
		}
	}
	for _, want := range []error{ErrAdminUserNotFound, ErrAdminUserStale, ErrEmailAlreadyExists, ErrCustomerNumberAlreadyExists} {
		repository := &adminDetailRepositoryStub{current: AdminCreatedUser{Role: RoleAdmin, CustomerType: CustomerIndividual}, putErr: want}
		if _, err := NewAdminDetailService(repository).Update(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, 9, base); !errors.Is(err, want) {
			t.Fatal("controlled repository error lost")
		}
	}
}
