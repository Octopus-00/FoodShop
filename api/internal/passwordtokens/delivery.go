package passwordtokens

import (
	"context"
	"errors"

	"foodshop/api/internal/mailer"
	"foodshop/api/internal/users"
)

var ErrMailDelivery = errors.New("password mail delivery failed")

type UserFinder interface {
	FindByEmail(context.Context, string) (users.User, error)
}
type DeliveryService struct {
	tokens    *Service
	users     UserFinder
	mailer    mailer.PasswordMailer
	publicURL string
}

func NewDeliveryService(tokens *Service, finder UserFinder, sender mailer.PasswordMailer, publicURL string) *DeliveryService {
	return &DeliveryService{tokens: tokens, users: finder, mailer: sender, publicURL: publicURL}
}

func (s *DeliveryService) Forgot(ctx context.Context, email string) {
	canonical, err := users.CanonicalizeEmail(email)
	if err != nil {
		return
	}
	u, err := s.users.FindByEmail(ctx, canonical)
	if err != nil || !u.Active || u.PasswordHash == "" {
		return
	}
	issued, err := s.tokens.IssueReset(ctx, nil, u.ID)
	if err != nil {
		return
	}
	link, err := mailer.BuildPasswordLink(s.publicURL, "/reset-password", issued.RawToken)
	if err != nil || s.mailer.SendPasswordReset(ctx, mailer.PasswordLinkMail{RecipientEmail: issued.Token.EmailAtIssue, RecipientName: issued.Token.RecipientName, Link: link, ExpiresAt: issued.Token.ExpiresAt}) != nil {
		_ = s.tokens.RevokeIssued(context.Background(), issued.Token.ID)
	}
}
func (s *DeliveryService) AdminInvitation(ctx context.Context, actor Actor, target int64) error {
	return s.admin(ctx, actor, target, true)
}
func (s *DeliveryService) AdminReset(ctx context.Context, actor Actor, target int64) error {
	return s.admin(ctx, actor, target, false)
}
func (s *DeliveryService) admin(ctx context.Context, actor Actor, target int64, invitation bool) error {
	var issued IssuedToken
	var err error
	if invitation {
		issued, err = s.tokens.IssueInvitation(ctx, actor, target)
	} else {
		issued, err = s.tokens.IssueReset(ctx, &actor, target)
	}
	if err != nil {
		return err
	}
	path := "/reset-password"
	if invitation {
		path = "/set-password"
	}
	link, err := mailer.BuildPasswordLink(s.publicURL, path, issued.RawToken)
	if err == nil {
		message := mailer.PasswordLinkMail{RecipientEmail: issued.Token.EmailAtIssue, RecipientName: issued.Token.RecipientName, Link: link, ExpiresAt: issued.Token.ExpiresAt}
		if invitation {
			err = s.mailer.SendPasswordInvitation(ctx, message)
		} else {
			err = s.mailer.SendPasswordReset(ctx, message)
		}
	}
	if err != nil {
		_ = s.tokens.RevokeIssued(context.Background(), issued.Token.ID)
		return ErrMailDelivery
	}
	return nil
}
