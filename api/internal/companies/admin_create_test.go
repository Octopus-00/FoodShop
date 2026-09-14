package companies

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/mailer"
)

type atomicCreatorStub struct {
	params AtomicCreateParams
	result CreatedCompany
	err    error
	calls  int
}
type companyCreateMailerStub struct{ err error }

func (m companyCreateMailerStub) SendPasswordInvitation(context.Context, mailer.PasswordLinkMail) error {
	return m.err
}
func (m companyCreateMailerStub) SendPasswordReset(context.Context, mailer.PasswordLinkMail) error {
	return m.err
}

func TestCompanyCreateInvitationFailurePreservesAccountAndRevokesToken(t *testing.T) {
	repo := &atomicCreatorStub{result: CreatedCompany{ID: 8, MainAccount: CreatedMainAccount{Email: "login@example.invalid", FirstName: "Alice", LastName: "Example"}, InvitationTokenID: 11, InvitationExpiresAt: time.Now().Add(time.Hour)}}
	revoked := int64(0)
	service := NewCreateService(repo, nil).WithInvitation(func() (string, []byte, error) { return "raw", make([]byte, 32), nil }, companyCreateMailerStub{err: errors.New("smtp")}, "http://localhost:4200", func(_ context.Context, id int64) error { revoked = id; return nil })
	created, err := service.Create(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, CreateInput{MainAccount: CreateMainAccountInput{Email: "login@example.invalid", FirstName: "Alice", LastName: "Example"}, Company: CreateCompanyInput{Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse"}})
	if err != nil || created.PasswordSetupStatus != "DELIVERY_FAILED" || revoked != 11 || len(repo.params.InvitationTokenHash) != 32 || repo.params.MainAccount.PasswordHash != "" {
		t.Fatal("delivery compensation contract")
	}
}

func (s *atomicCreatorStub) CreateCompanyWithMainAccount(_ context.Context, params AtomicCreateParams) (CreatedCompany, error) {
	s.calls++
	s.params = params
	return s.result, s.err
}

func TestCreateServiceValidatesHashesBeforeRepository(t *testing.T) {
	repository := &atomicCreatorStub{result: CreatedCompany{ID: 8}}
	password := "  fictitious password  "
	hashed := false
	service := NewCreateService(repository, func(value string) (string, error) {
		if value != password || repository.calls != 0 {
			t.Fatal("password transformed or repository called before hash")
		}
		hashed = true
		return "fictitious-hash", nil
	})
	number, accountPhone, companyEmail, companyPhone := " CLIENT-1 ", "  ", "Sales@Example.INVALID", " +41 00 "
	created, err := service.Create(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, CreateInput{
		MainAccount: CreateMainAccountInput{CustomerNumber: &number, Email: "Login@Example.INVALID", Password: password, FirstName: " Alice ", LastName: " Example ", Phone: &accountPhone},
		Company:     CreateCompanyInput{Name: " Company ", Email: &companyEmail, Phone: &companyPhone, Address: " Rue 1 ", PostalCode: " 1000 ", Locality: " Lausanne ", Country: " Suisse "},
	})
	if err != nil || created.ID != 8 || !hashed || repository.calls != 1 {
		t.Fatal("valid company creation failed")
	}
	p := repository.params
	if p.MainAccount.Email != "login@example.invalid" || p.MainAccount.PasswordHash != "fictitious-hash" || p.MainAccount.CustomerNumber == nil || *p.MainAccount.CustomerNumber != "CLIENT-1" || p.MainAccount.Phone != nil {
		t.Fatal("main account canonicalization mismatch")
	}
	if p.Company.Name != "Company" || p.Company.Email == nil || *p.Company.Email != "sales@example.invalid" || p.Company.Phone == nil || *p.Company.Phone != "+41 00" || p.Company.Address != "Rue 1" {
		t.Fatal("company canonicalization mismatch")
	}
}

func TestCreateServiceRejectsInvalidInputs(t *testing.T) {
	base := validCompanyCreateInput()
	tests := []struct {
		name  string
		actor AdminActor
		edit  func(*CreateInput)
	}{
		{"non_admin", AdminActor{UserID: 1, Role: "USER"}, nil},
		{"missing_actor", AdminActor{Role: "ADMIN"}, nil},
		{"email_space", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.MainAccount.Email = " user@example.invalid" }},
		{"short_password", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.MainAccount.Password = "1234567" }},
		{"long_password", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.MainAccount.Password = strings.Repeat("x", 1025) }},
		{"blank_first_name", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.MainAccount.FirstName = "  " }},
		{"blank_number", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { v := "  "; x.MainAccount.CustomerNumber = &v }},
		{"blank_name", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.Company.Name = " " }},
		{"company_email_space", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { v := " sales@example.invalid "; x.Company.Email = &v }},
		{"missing_address", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.Company.Address = "" }},
		{"missing_postal", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.Company.PostalCode = "" }},
		{"missing_locality", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.Company.Locality = "" }},
		{"missing_country", AdminActor{UserID: 1, Role: "ADMIN"}, func(x *CreateInput) { x.Company.Country = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := base
			if test.edit != nil {
				test.edit(&input)
			}
			repository := &atomicCreatorStub{}
			_, err := NewCreateService(repository, func(string) (string, error) { return "hash", nil }).Create(context.Background(), test.actor, input)
			if err == nil || repository.calls != 0 {
				t.Fatal("invalid input reached repository")
			}
		})
	}
}

func TestCreateServiceDoesNotOpenPersistenceOnHashFailure(t *testing.T) {
	repository := &atomicCreatorStub{}
	_, err := NewCreateService(repository, func(string) (string, error) { return "", errors.New("private") }).Create(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, validCompanyCreateInput())
	if err == nil || repository.calls != 0 || strings.Contains(err.Error(), "private") {
		t.Fatal("hash failure leaked or reached repository")
	}
}

func validCompanyCreateInput() CreateInput {
	return CreateInput{
		MainAccount: CreateMainAccountInput{Email: "login@example.invalid", Password: "1234567890", FirstName: "Alice", LastName: "Example"},
		Company:     CreateCompanyInput{Name: "Company", Address: "Rue 1", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse"},
	}
}
