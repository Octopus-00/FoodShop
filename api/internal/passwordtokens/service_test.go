package passwordtokens

import (
	"context"
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
)

type storeStub struct {
	issued   IssueParams
	consumed ConsumeParams
	issueErr error
	useErr   error
}

func (s *storeStub) Issue(_ context.Context, params IssueParams) (PasswordToken, error) {
	s.issued = params
	return PasswordToken{ID: 7, UserID: params.UserID, Purpose: params.Purpose, TokenHash: params.TokenHash}, s.issueErr
}

func (s *storeStub) Consume(_ context.Context, params ConsumeParams) error {
	s.consumed = params
	return s.useErr
}
func (s *storeStub) Revoke(context.Context, int64) error { return nil }

func TestIssueInvitationAndResetContracts(t *testing.T) {
	for _, test := range []struct {
		name    string
		call    func(*Service) (IssuedToken, error)
		purpose Purpose
		event   EventType
		actor   bool
	}{
		{"invitation", func(s *Service) (IssuedToken, error) {
			return s.IssueInvitation(context.Background(), Actor{UserID: 5, Role: "ADMIN"}, 9)
		}, PurposeInvitation, EventInvitationCreated, true},
		{"public_reset", func(s *Service) (IssuedToken, error) {
			return s.IssueReset(context.Background(), nil, 9)
		}, PurposeReset, EventResetRequested, false},
		{"admin_reset", func(s *Service) (IssuedToken, error) {
			return s.IssueReset(context.Background(), &Actor{UserID: 5, Role: "ADMIN"}, 9)
		}, PurposeReset, EventAdminReset, true},
		{"terminal_reset", func(s *Service) (IssuedToken, error) {
			return s.IssueTerminalReset(context.Background(), 9)
		}, PurposeReset, EventTerminalReset, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &storeStub{}
			service := NewService(store, func(string) (string, error) { return "hash", nil })
			service.generateSecret = func() (string, []byte, error) { return "raw-secret", make([]byte, 32), nil }
			issued, err := test.call(service)
			if err != nil || issued.RawToken != "raw-secret" || store.issued.Purpose != test.purpose || store.issued.EventType != test.event || len(store.issued.TokenHash) != 32 {
				t.Fatal("issue contract mismatch")
			}
			if (store.issued.InitiatedByUserID != nil) != test.actor {
				t.Fatal("actor persistence mismatch")
			}
		})
	}
}

func TestAdminIssueAuthorization(t *testing.T) {
	service := NewService(&storeStub{}, func(string) (string, error) { return "hash", nil })
	for _, actor := range []Actor{{}, {UserID: 1, Role: "USER"}} {
		if _, err := service.IssueInvitation(context.Background(), actor, 9); !errors.Is(err, ErrIssueForbidden) {
			t.Fatal("unauthorized invitation accepted")
		}
		if _, err := service.IssueReset(context.Background(), &actor, 9); !errors.Is(err, ErrIssueForbidden) {
			t.Fatal("unauthorized reset accepted")
		}
	}
}

func TestConsumeValidatesBeforeHashAndPreservesPassword(t *testing.T) {
	raw, _, err := GenerateSecret()
	if err != nil {
		t.Fatal("generate test secret")
	}
	for _, purpose := range []Purpose{PurposeInvitation, PurposeReset} {
		store := &storeStub{}
		hashCalls := 0
		service := NewService(store, func(password string) (string, error) {
			hashCalls++
			if password != "  pass  " {
				t.Fatal("password transformed")
			}
			return "argon-hash", nil
		})
		var consumeErr error
		if purpose == PurposeInvitation {
			consumeErr = service.SetInvitedPassword(context.Background(), raw, "  pass  ")
		} else {
			consumeErr = service.ResetPassword(context.Background(), raw, "  pass  ")
		}
		if consumeErr != nil || hashCalls != 1 || store.consumed.Purpose != purpose || store.consumed.PasswordHash != "argon-hash" || len(store.consumed.TokenHash) != 32 {
			t.Fatal("consume contract mismatch")
		}
	}

	store := &storeStub{}
	hashCalls := 0
	service := NewService(store, func(string) (string, error) { hashCalls++; return "hash", nil })
	if err := service.ResetPassword(context.Background(), raw, strings.Repeat("x", 7)); !errors.Is(err, auth.ErrInvalidPassword) {
		t.Fatal("short password accepted")
	}
	if hashCalls != 0 {
		t.Fatal("invalid password was hashed")
	}
	if err := service.ResetPassword(context.Background(), "malformed", "12345678"); !errors.Is(err, ErrInvalidToken) || hashCalls != 0 {
		t.Fatal("malformed token was hashed")
	}
}

func TestServiceDoesNotExposeSensitiveDependencyErrors(t *testing.T) {
	sensitive := errors.New("sensitive raw token and password")
	store := &storeStub{issueErr: sensitive}
	service := NewService(store, func(string) (string, error) { return "hash", nil })
	service.generateSecret = func() (string, []byte, error) { return "raw", make([]byte, 32), nil }
	_, err := service.IssueInvitation(context.Background(), Actor{UserID: 1, Role: "ADMIN"}, 2)
	if err == nil || strings.Contains(err.Error(), sensitive.Error()) {
		t.Fatal("sensitive issue error exposed")
	}
}
