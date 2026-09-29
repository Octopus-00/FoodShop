package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"foodshop/api/internal/mailer"
)

var (
	ErrBootstrapInvalidInput = errors.New("invalid bootstrap admin input")
	ErrBootstrapRefused      = errors.New("bootstrap admin state refused")
	ErrBootstrapDelivery     = errors.New("bootstrap admin invitation delivery failed")
	ErrBootstrapCompensation = errors.New("bootstrap admin invitation compensation failed")
)

type BootstrapAdminCreateInput struct {
	Email, FirstName, LastName string
}

type BootstrapAdminRecoverInput struct {
	AdminID                 int64
	ExpectedEmail, NewEmail string
}

type BootstrapAdminParams struct {
	AdminID                    int64
	Email, FirstName, LastName string
	ExpectedEmail, NewEmail    string
	InvitationTokenHash        []byte
	InvitationLifetime         time.Duration
}

type BootstrapAdminResult struct {
	ID, InvitationTokenID      int64
	Email, FirstName, LastName string
	InvitationExpiresAt        time.Time
	Created, EmailChanged      bool
}

type BootstrapAdminRepository interface {
	CreateFirstAdmin(context.Context, BootstrapAdminParams) (BootstrapAdminResult, error)
	RecoverFirstAdmin(context.Context, BootstrapAdminParams) (BootstrapAdminResult, error)
	RevokeBootstrapInvitation(context.Context, int64) error
}

type BootstrapAdminService struct {
	repository       BootstrapAdminRepository
	generateSecret   func() (string, []byte, error)
	invitationPeriod time.Duration
	mailer           mailer.PasswordMailer
	publicURL        string
}

func NewBootstrapAdminService(repository BootstrapAdminRepository, generateSecret func() (string, []byte, error), invitationPeriod time.Duration, sender mailer.PasswordMailer, publicURL string) *BootstrapAdminService {
	return &BootstrapAdminService{repository: repository, generateSecret: generateSecret, invitationPeriod: invitationPeriod, mailer: sender, publicURL: publicURL}
}

func (s *BootstrapAdminService) Create(ctx context.Context, input BootstrapAdminCreateInput) (BootstrapAdminResult, error) {
	if s == nil || s.repository == nil {
		return BootstrapAdminResult{}, fmt.Errorf("bootstrap admin dependencies unavailable")
	}
	validated, _, err := validateAdminCreate(AdminCreateInput{Role: RoleAdmin, CustomerType: CustomerIndividual, Email: input.Email, FirstName: input.FirstName, LastName: input.LastName})
	if err != nil {
		return BootstrapAdminResult{}, ErrBootstrapInvalidInput
	}
	params := BootstrapAdminParams{Email: validated.Email, FirstName: validated.FirstName, LastName: validated.LastName}
	return s.issue(ctx, params, s.repository.CreateFirstAdmin)
}

func (s *BootstrapAdminService) Recover(ctx context.Context, input BootstrapAdminRecoverInput) (BootstrapAdminResult, error) {
	if s == nil || s.repository == nil {
		return BootstrapAdminResult{}, fmt.Errorf("bootstrap admin dependencies unavailable")
	}
	if input.AdminID <= 0 {
		return BootstrapAdminResult{}, ErrBootstrapInvalidInput
	}
	expected, err := CanonicalizeEmail(input.ExpectedEmail)
	if err != nil {
		return BootstrapAdminResult{}, ErrBootstrapInvalidInput
	}
	newEmail := ""
	if input.NewEmail != "" {
		newEmail, err = CanonicalizeEmail(input.NewEmail)
		if err != nil || newEmail == expected {
			return BootstrapAdminResult{}, ErrBootstrapInvalidInput
		}
	}
	params := BootstrapAdminParams{AdminID: input.AdminID, ExpectedEmail: expected, NewEmail: newEmail}
	return s.issue(ctx, params, s.repository.RecoverFirstAdmin)
}

func (s *BootstrapAdminService) issue(ctx context.Context, params BootstrapAdminParams, persist func(context.Context, BootstrapAdminParams) (BootstrapAdminResult, error)) (BootstrapAdminResult, error) {
	if s == nil || s.repository == nil || s.generateSecret == nil || s.mailer == nil || s.invitationPeriod <= 0 {
		return BootstrapAdminResult{}, fmt.Errorf("bootstrap admin dependencies unavailable")
	}
	raw, digest, err := s.generateSecret()
	if err != nil || raw == "" || len(digest) != 32 {
		return BootstrapAdminResult{}, fmt.Errorf("bootstrap admin secret generation failed")
	}
	params.InvitationTokenHash = digest
	params.InvitationLifetime = s.invitationPeriod
	result, err := persist(ctx, params)
	if err != nil {
		return BootstrapAdminResult{}, err
	}
	link, deliveryErr := mailer.BuildPasswordLink(s.publicURL, "/set-password", raw)
	if deliveryErr == nil {
		deliveryErr = s.mailer.SendPasswordInvitation(ctx, mailer.PasswordLinkMail{
			RecipientEmail: result.Email,
			RecipientName:  result.FirstName + " " + result.LastName,
			Link:           link,
			ExpiresAt:      result.InvitationExpiresAt,
		})
	}
	if deliveryErr == nil {
		return result, nil
	}
	compensationCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.repository.RevokeBootstrapInvitation(compensationCtx, result.InvitationTokenID); err != nil {
		return result, ErrBootstrapCompensation
	}
	return result, ErrBootstrapDelivery
}
