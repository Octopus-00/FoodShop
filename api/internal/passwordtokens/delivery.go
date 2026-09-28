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
	// Cette méthode ne retourne volontairement aucun état au Handler : compte
	// absent, inactif, sans mot de passe ou panne d'envoi restent indiscernables
	// pour l'appelant public de Forgot.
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
	// Si le secret brut n'a pas pu être livré, révoquer son digest persistant
	// empêche qu'un lien dont l'envoi est incertain demeure utilisable.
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
	// Invitation et reset divergent par leur purpose, leur durée et le prérequis
	// de mot de passe ; Service et Store restent les autorités de ces règles.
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
