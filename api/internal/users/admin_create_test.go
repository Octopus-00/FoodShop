package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/mailer"
)

type adminCreateRepositoryStub struct {
	params AdminCreateParams
	result AdminCreatedUser
	err    error
	calls  int
}
type adminCreateMailerStub struct {
	err   error
	calls int
}

func (m *adminCreateMailerStub) SendPasswordInvitation(context.Context, mailer.PasswordLinkMail) error {
	m.calls++
	return m.err
}
func (m *adminCreateMailerStub) SendPasswordReset(context.Context, mailer.PasswordLinkMail) error {
	return m.err
}

func TestAdminCreateInvitationDeliveryStatus(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		sendErr      error
		revoked      bool
	}{{"sent", "INVITATION_SENT", nil, false}, {"failure", "DELIVERY_FAILED", errors.New("smtp"), true}} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &adminCreateRepositoryStub{result: AdminCreatedUser{ID: 7, Email: "user@example.invalid", FirstName: "Alice", LastName: "Example", InvitationTokenID: 9, InvitationExpiresAt: time.Now().Add(time.Hour)}}
			sender := &adminCreateMailerStub{err: tc.sendErr}
			revoked := false
			service := NewAdminCreateService(repo, nil).WithInvitation(func() (string, []byte, error) { return "raw", make([]byte, 32), nil }, sender, "http://localhost:4200", func(context.Context, int64) error { revoked = true; return nil })
			created, err := service.Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, AdminCreateInput{Role: RoleEmployee, CustomerType: CustomerIndividual, Email: "user@example.invalid", FirstName: "Alice", LastName: "Example"})
			if err != nil || created.PasswordSetupStatus != tc.status || sender.calls != 1 || revoked != tc.revoked || repo.params.PasswordHash != "" || len(repo.params.InvitationTokenHash) != 32 {
				t.Fatal("invitation delivery contract")
			}
		})
	}
}

func (s *adminCreateRepositoryStub) CreateAdminUser(_ context.Context, params AdminCreateParams) (AdminCreatedUser, error) {
	s.calls++
	s.params = params
	return s.result, s.err
}

func TestAdminCreateServiceCanonicalizesAndHashesExactPassword(t *testing.T) {
	repository := &adminCreateRepositoryStub{result: AdminCreatedUser{ID: 7, Active: true}}
	hashCalls := 0
	password := "  fictitious initial password  "
	service := NewAdminCreateService(repository, func(got string) (string, error) {
		hashCalls++
		if got != password {
			t.Fatal("password transformed")
		}
		return "fictitious-hash", nil
	})
	address, postalCode, locality, country := " Rue Exemple 1 ", " 1000 ", " Lausanne ", " Suisse "
	phone, customerNumber := "   ", " CLIENT-1 "
	result, err := service.Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, AdminCreateInput{
		Role: RoleUser, CustomerType: CustomerIndividual, CustomerNumber: &customerNumber,
		Email: "Client@Example.INVALID", Password: password, FirstName: " Alice ", LastName: " Exemple ",
		Phone: &phone, Address: &address, PostalCode: &postalCode, Locality: &locality, Country: &country,
	})
	if err != nil || result.ID != 7 || repository.calls != 1 || hashCalls != 1 {
		t.Fatal("valid user creation failed")
	}
	if repository.params.Email != "client@example.invalid" || repository.params.FirstName != "Alice" ||
		repository.params.LastName != "Exemple" || repository.params.Phone != nil ||
		repository.params.CustomerNumber == nil || *repository.params.CustomerNumber != "CLIENT-1" ||
		repository.params.Address == nil || *repository.params.Address != "Rue Exemple 1" ||
		repository.params.PasswordHash != "fictitious-hash" {
		t.Fatal("canonical create parameters mismatch")
	}
}

func TestAdminCreateServiceRoleAndAddressPolicy(t *testing.T) {
	validPassword := strings.Repeat("p", 10)
	address, postalCode, locality, country := "Rue", "1000", "Lausanne", "Suisse"
	base := AdminCreateInput{Role: RoleUser, CustomerType: CustomerIndividual, Email: "user@example.invalid", Password: validPassword, FirstName: "Alice", LastName: "Exemple", Address: &address, PostalCode: &postalCode, Locality: &locality, Country: &country}
	for _, test := range []struct {
		name  string
		actor AdminCreateActor
		edit  func(*AdminCreateInput)
	}{
		{"non_admin", AdminCreateActor{UserID: 1, Role: RoleUser}, nil},
		{"company_user", AdminCreateActor{UserID: 1, Role: RoleAdmin}, func(x *AdminCreateInput) { x.CustomerType = CustomerCompany }},
		{"employee_company", AdminCreateActor{UserID: 1, Role: RoleAdmin}, func(x *AdminCreateInput) { x.Role, x.CustomerType = RoleEmployee, CustomerCompany }},
		{"admin_company", AdminCreateActor{UserID: 1, Role: RoleAdmin}, func(x *AdminCreateInput) { x.Role, x.CustomerType = RoleAdmin, CustomerCompany }},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := base
			if test.edit != nil {
				test.edit(&input)
			}
			repository := &adminCreateRepositoryStub{}
			_, err := NewAdminCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), test.actor, input)
			if err == nil || repository.calls != 0 {
				t.Fatal("invalid creation reached repository")
			}
		})
	}
	for _, field := range []string{"address", "postal_code", "locality", "country"} {
		for _, empty := range []bool{false, true} {
			t.Run("individual_invalid_"+field, func(t *testing.T) {
				input := base
				var value *string
				if empty {
					blank := "   "
					value = &blank
				}
				switch field {
				case "address":
					input.Address = value
				case "postal_code":
					input.PostalCode = value
				case "locality":
					input.Locality = value
				case "country":
					input.Country = value
				}
				repository := &adminCreateRepositoryStub{}
				_, err := NewAdminCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, input)
				if !errors.Is(err, ErrInvalidAdminUser) || repository.calls != 0 {
					t.Fatal("invalid individual address reached repository")
				}
			})
		}
	}
	for _, role := range []string{RoleEmployee, RoleAdmin} {
		input := base
		input.Role, input.Address, input.PostalCode, input.Locality, input.Country = role, nil, nil, nil, nil
		repository := &adminCreateRepositoryStub{result: AdminCreatedUser{ID: 1}}
		if _, err := NewAdminCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, input); err != nil || repository.calls != 1 {
			t.Fatalf("optional address rejected for %s", role)
		}
	}
	for _, role := range []string{RoleEmployee, RoleAdmin} {
		partial := base
		partial.Role, partial.PostalCode, partial.Locality, partial.Country = role, nil, nil, nil
		repository := &adminCreateRepositoryStub{result: AdminCreatedUser{ID: 1}}
		if _, err := NewAdminCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, partial); err != nil {
			t.Fatalf("partial address rejected for %s", role)
		}
	}
}

func TestAdminCreateServiceTextValidation(t *testing.T) {
	base := validAdminCreateInput()
	for _, edit := range []func(*AdminCreateInput){
		func(x *AdminCreateInput) { x.Email = " user@example.invalid" },
		func(x *AdminCreateInput) { x.FirstName = "" },
		func(x *AdminCreateInput) { x.FirstName = "   " },
		func(x *AdminCreateInput) { x.LastName = strings.Repeat("x", 101) },
		func(x *AdminCreateInput) { value := "   "; x.CustomerNumber = &value },
		func(x *AdminCreateInput) { value := strings.Repeat("x", 51); x.Phone = &value },
		func(x *AdminCreateInput) { value := strings.Repeat("x", 256); x.Address = &value },
	} {
		input := base
		edit(&input)
		repository := &adminCreateRepositoryStub{}
		_, err := NewAdminCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, input)
		if !errors.Is(err, ErrInvalidAdminUser) || repository.calls != 0 {
			t.Fatal("invalid text reached repository")
		}
	}
}

func TestAdminCreateServicePasswordBoundariesAndFailures(t *testing.T) {
	base := validAdminCreateInput()
	for _, password := range []string{strings.Repeat("x", 7), strings.Repeat("é", 513), string([]byte{0xff, 'a', 'b', 'c', 'd', 'e', 'f', 'g'})} {
		input := base
		input.Password = password
		repository := &adminCreateRepositoryStub{}
		_, err := NewAdminCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, input)
		if !errors.Is(err, ErrInvalidAdminUser) || repository.calls != 0 {
			t.Fatal("invalid password accepted")
		}
	}
	for _, password := range []string{strings.Repeat("x", 8), strings.Repeat("é", 8)} {
		input := base
		input.Password = password
		repository := &adminCreateRepositoryStub{result: AdminCreatedUser{ID: 1}}
		if _, err := NewAdminCreateService(repository, func(got string) (string, error) {
			if got != password {
				t.Fatal("password transformed")
			}
			return "hash", nil
		}).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, input); err != nil {
			t.Fatal("valid password rejected")
		}
	}
	repository := &adminCreateRepositoryStub{}
	_, err := NewAdminCreateService(repository, func(string) (string, error) { return "", errors.New("private") }).Create(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, base)
	if err == nil || strings.Contains(err.Error(), "private") || repository.calls != 0 {
		t.Fatal("hash failure leaked or persisted")
	}
}

func validAdminCreateInput() AdminCreateInput {
	address, postalCode, locality, country := "Rue", "1000", "Lausanne", "Suisse"
	return AdminCreateInput{Role: RoleUser, CustomerType: CustomerIndividual, Email: "user@example.invalid", Password: strings.Repeat("p", 10), FirstName: "Alice", LastName: "Exemple", Address: &address, PostalCode: &postalCode, Locality: &locality, Country: &country}
}
