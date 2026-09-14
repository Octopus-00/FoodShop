package passwordtokens

import (
	"context"
	"errors"
	"testing"
	"time"

	"foodshop/api/internal/mailer"
	"foodshop/api/internal/users"
)

type finderStub struct {
	user users.User
	err  error
}

func (f finderStub) FindByEmail(context.Context, string) (users.User, error) { return f.user, f.err }

type mailStub struct {
	invitations, resets int
	err                 error
	message             mailer.PasswordLinkMail
}

func (m *mailStub) SendPasswordInvitation(_ context.Context, p mailer.PasswordLinkMail) error {
	m.invitations++
	m.message = p
	return m.err
}
func (m *mailStub) SendPasswordReset(_ context.Context, p mailer.PasswordLinkMail) error {
	m.resets++
	m.message = p
	return m.err
}

type deliveryStore struct {
	storeStub
	revoked int64
}

func (s *deliveryStore) Issue(_ context.Context, p IssueParams) (PasswordToken, error) {
	return PasswordToken{ID: 7, UserID: p.UserID, EmailAtIssue: "user@example.invalid", RecipientName: "Alice Exemple", ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (s *deliveryStore) Revoke(_ context.Context, id int64) error { s.revoked = id; return nil }

func TestForgotIsOpaqueAndCompensatesMailerFailure(t *testing.T) {
	for _, tc := range []struct {
		name             string
		user             users.User
		findErr, mailErr error
		calls            int
		revoked          int64
	}{{"known", users.User{ID: 1, Active: true, PasswordHash: "hash"}, nil, nil, 1, 0}, {"unknown", users.User{}, users.ErrUserNotFound, nil, 0, 0}, {"inactive", users.User{ID: 1, Active: false, PasswordHash: "hash"}, nil, nil, 0, 0}, {"unset", users.User{ID: 1, Active: true}, nil, nil, 0, 0}, {"mail failure", users.User{ID: 1, Active: true, PasswordHash: "hash"}, nil, errors.New("down"), 1, 7}} {
		t.Run(tc.name, func(t *testing.T) {
			store := &deliveryStore{}
			tokens := NewService(store, func(string) (string, error) { return "hash", nil })
			tokens.generateSecret = func() (string, []byte, error) { return "raw", make([]byte, 32), nil }
			sender := &mailStub{err: tc.mailErr}
			NewDeliveryService(tokens, finderStub{tc.user, tc.findErr}, sender, "http://localhost:4200").Forgot(context.Background(), "user@example.invalid")
			if sender.resets != tc.calls || store.revoked != tc.revoked {
				t.Fatalf("calls=%d revoked=%d", sender.resets, store.revoked)
			}
		})
	}
}

func TestAdminDeliveryInvitationAndReset(t *testing.T) {
	for _, test := range []struct {
		name       string
		invitation bool
		mailErr    error
		wantErr    bool
	}{
		{"invitation success", true, nil, false},
		{"invitation timeout", true, context.DeadlineExceeded, true},
		{"invitation failure", true, errors.New("smtp rejected"), true},
		{"reset success", false, nil, false},
		{"reset timeout", false, context.DeadlineExceeded, true},
		{"reset failure", false, errors.New("smtp rejected"), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &deliveryStore{}
			tokens := NewService(store, func(string) (string, error) { return "hash", nil })
			tokens.generateSecret = func() (string, []byte, error) { return "raw", make([]byte, 32), nil }
			sender := &mailStub{err: test.mailErr}
			delivery := NewDeliveryService(tokens, finderStub{}, sender, "http://localhost:4200")
			var err error
			if test.invitation {
				err = delivery.AdminInvitation(context.Background(), Actor{UserID: 2, Role: "ADMIN"}, 1)
			} else {
				err = delivery.AdminReset(context.Background(), Actor{UserID: 2, Role: "ADMIN"}, 1)
			}
			if errors.Is(err, ErrMailDelivery) != test.wantErr {
				t.Fatalf("mail error=%v", err)
			}
			if test.wantErr && store.revoked != 7 {
				t.Fatal("issued token was not revoked")
			}
			if !test.wantErr && store.revoked != 0 {
				t.Fatal("successful token was revoked")
			}
			if test.invitation && sender.invitations != 1 {
				t.Fatal("invitation was not sent")
			}
			if !test.invitation && sender.resets != 1 {
				t.Fatal("reset was not sent")
			}
		})
	}
}
