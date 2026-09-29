package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/mailer"
)

type bootstrapRepositoryStub struct {
	createResult, recoverResult BootstrapAdminResult
	createErr, recoverErr       error
	createParams, recoverParams BootstrapAdminParams
	revokeErr                   error
	revokedToken                int64
}

func (s *bootstrapRepositoryStub) CreateFirstAdmin(_ context.Context, params BootstrapAdminParams) (BootstrapAdminResult, error) {
	s.createParams = params
	return s.createResult, s.createErr
}
func (s *bootstrapRepositoryStub) RecoverFirstAdmin(_ context.Context, params BootstrapAdminParams) (BootstrapAdminResult, error) {
	s.recoverParams = params
	return s.recoverResult, s.recoverErr
}
func (s *bootstrapRepositoryStub) RevokeBootstrapInvitation(_ context.Context, tokenID int64) error {
	s.revokedToken = tokenID
	return s.revokeErr
}

type bootstrapMailerStub struct {
	message mailer.PasswordLinkMail
	err     error
	calls   int
}

func (s *bootstrapMailerStub) SendPasswordInvitation(_ context.Context, message mailer.PasswordLinkMail) error {
	s.calls++
	s.message = message
	return s.err
}
func (s *bootstrapMailerStub) SendPasswordReset(context.Context, mailer.PasswordLinkMail) error {
	return errors.New("unexpected reset")
}

func newBootstrapService(repository *bootstrapRepositoryStub, sender *bootstrapMailerStub) *BootstrapAdminService {
	return NewBootstrapAdminService(repository, func() (string, []byte, error) {
		return "raw-secret-never-log", make([]byte, 32), nil
	}, 48*time.Hour, sender, "https://foodshop.example")
}

func bootstrapResult(created bool) BootstrapAdminResult {
	return BootstrapAdminResult{ID: 7, InvitationTokenID: 11, Email: "admin@example.com", FirstName: "Onur", LastName: "Dogan", InvitationExpiresAt: time.Now().Add(48 * time.Hour), Created: created}
}

func TestBootstrapAdminCreateValidatesAndCanonicalizes(t *testing.T) {
	repository := &bootstrapRepositoryStub{createResult: bootstrapResult(true)}
	sender := &bootstrapMailerStub{}
	result, err := newBootstrapService(repository, sender).Create(context.Background(), BootstrapAdminCreateInput{Email: "Admin@Example.COM", FirstName: " Onur ", LastName: " Dogan "})
	if err != nil || !result.Created || sender.calls != 1 {
		t.Fatalf("result=%+v err=%v calls=%d", result, err, sender.calls)
	}
	if repository.createParams.Email != "admin@example.com" || repository.createParams.FirstName != "Onur" || repository.createParams.LastName != "Dogan" || len(repository.createParams.InvitationTokenHash) != 32 || repository.createParams.InvitationLifetime != 48*time.Hour {
		t.Fatalf("params=%+v", repository.createParams)
	}
	if sender.message.RecipientEmail != result.Email || !strings.Contains(sender.message.Link, "#token=") {
		t.Fatalf("message=%+v", sender.message)
	}
}

func TestBootstrapAdminInputValidation(t *testing.T) {
	service := newBootstrapService(&bootstrapRepositoryStub{}, &bootstrapMailerStub{})
	for _, input := range []BootstrapAdminCreateInput{
		{},
		{Email: " admin@example.com", FirstName: "Onur", LastName: "Dogan"},
		{Email: "admin@example.com", FirstName: " ", LastName: "Dogan"},
		{Email: "admin@example.com", FirstName: "Onur", LastName: strings.Repeat("x", 101)},
	} {
		if _, err := service.Create(context.Background(), input); !errors.Is(err, ErrBootstrapInvalidInput) {
			t.Fatalf("input=%+v err=%v", input, err)
		}
	}
	for _, input := range []BootstrapAdminRecoverInput{
		{},
		{AdminID: 7, ExpectedEmail: "bad"},
		{AdminID: 7, ExpectedEmail: "admin@example.com", NewEmail: "bad"},
		{AdminID: 7, ExpectedEmail: "admin@example.com", NewEmail: "ADMIN@example.com"},
	} {
		if _, err := service.Recover(context.Background(), input); !errors.Is(err, ErrBootstrapInvalidInput) {
			t.Fatalf("input=%+v err=%v", input, err)
		}
	}
}

func TestBootstrapAdminRecoverCanonicalizesExpectedAndNewEmail(t *testing.T) {
	repository := &bootstrapRepositoryStub{recoverResult: bootstrapResult(false)}
	service := newBootstrapService(repository, &bootstrapMailerStub{})
	_, err := service.Recover(context.Background(), BootstrapAdminRecoverInput{AdminID: 7, ExpectedEmail: "Admin@Example.COM", NewEmail: "New@Example.COM"})
	if err != nil || repository.recoverParams.AdminID != 7 || repository.recoverParams.ExpectedEmail != "admin@example.com" || repository.recoverParams.NewEmail != "new@example.com" {
		t.Fatalf("params=%+v err=%v", repository.recoverParams, err)
	}
}

func TestBootstrapAdminPreservesRepositoryRefusals(t *testing.T) {
	for _, refusal := range []error{ErrBootstrapRefused, ErrEmailAlreadyExists} {
		repository := &bootstrapRepositoryStub{createErr: refusal, recoverErr: refusal}
		service := newBootstrapService(repository, &bootstrapMailerStub{})
		if _, err := service.Create(context.Background(), BootstrapAdminCreateInput{Email: "admin@example.com", FirstName: "Onur", LastName: "Dogan"}); !errors.Is(err, refusal) {
			t.Fatalf("create error=%v", err)
		}
		if _, err := service.Recover(context.Background(), BootstrapAdminRecoverInput{AdminID: 7, ExpectedEmail: "admin@example.com"}); !errors.Is(err, refusal) {
			t.Fatalf("recover error=%v", err)
		}
	}
}

func TestBootstrapAdminSMTPFailureCompensation(t *testing.T) {
	for _, test := range []struct {
		name      string
		revokeErr error
		want      error
	}{
		{"revoked", nil, ErrBootstrapDelivery},
		{"revocation_failure", errors.New("private database detail"), ErrBootstrapCompensation},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &bootstrapRepositoryStub{createResult: bootstrapResult(true), revokeErr: test.revokeErr}
			sender := &bootstrapMailerStub{err: errors.New("private smtp detail")}
			result, err := newBootstrapService(repository, sender).Create(context.Background(), BootstrapAdminCreateInput{Email: "admin@example.com", FirstName: "Onur", LastName: "Dogan"})
			if result.ID != 7 || !errors.Is(err, test.want) || repository.revokedToken != 11 {
				t.Fatalf("result=%+v err=%v revoked=%d", result, err, repository.revokedToken)
			}
			if strings.Contains(err.Error(), "raw-secret") || strings.Contains(err.Error(), "private") {
				t.Fatal("sensitive detail leaked")
			}
		})
	}
}

func TestBootstrapAdminSecretGenerationFailureStopsPersistence(t *testing.T) {
	repository := &bootstrapRepositoryStub{}
	service := NewBootstrapAdminService(repository, func() (string, []byte, error) { return "private", nil, errors.New("private") }, 48*time.Hour, &bootstrapMailerStub{}, "https://foodshop.example")
	_, err := service.Create(context.Background(), BootstrapAdminCreateInput{Email: "admin@example.com", FirstName: "Onur", LastName: "Dogan"})
	if err == nil || repository.createParams.Email != "" || strings.Contains(err.Error(), "private") {
		t.Fatal("secret generation failure leaked or persisted")
	}
}
