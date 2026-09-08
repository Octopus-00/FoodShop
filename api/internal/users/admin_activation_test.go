package users

import (
	"context"
	"errors"
	"testing"
	"time"
)

type adminActivationRepositoryStub struct {
	calls    int
	targetID int64
	expected time.Time
	active   bool
	err      error
}

func (s *adminActivationRepositoryStub) SetAdminUserActive(_ context.Context, targetID int64, expected time.Time, active bool) error {
	s.calls++
	s.targetID, s.expected, s.active = targetID, expected, active
	return s.err
}

func TestAdminActivationServiceAuthorizationAndTransitions(t *testing.T) {
	version := time.Now().UTC()
	for _, test := range []struct {
		name      string
		actor     AdminCreateActor
		targetID  int64
		activate  bool
		want      error
		wantCalls int
	}{
		{"non_admin", AdminCreateActor{UserID: 2, Role: RoleUser}, 3, false, ErrAdminUserForbidden, 0},
		{"invalid_target", AdminCreateActor{UserID: 1, Role: RoleAdmin}, 0, false, ErrInvalidAdminUser, 0},
		{"missing_version", AdminCreateActor{UserID: 1, Role: RoleAdmin}, 3, true, ErrInvalidAdminUser, 0},
		{"self_deactivation", AdminCreateActor{UserID: 3, Role: RoleAdmin}, 3, false, ErrCannotDeactivateSelf, 0},
		{"deactivate", AdminCreateActor{UserID: 1, Role: RoleAdmin}, 3, false, nil, 1},
		{"activate", AdminCreateActor{UserID: 1, Role: RoleAdmin}, 3, true, nil, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &adminActivationRepositoryStub{}
			service := NewAdminActivationService(repository)
			expected := version
			if test.name == "missing_version" {
				expected = time.Time{}
			}
			var err error
			if test.activate {
				err = service.Activate(context.Background(), test.actor, test.targetID, expected)
			} else {
				err = service.Deactivate(context.Background(), test.actor, test.targetID, expected)
			}
			if !errors.Is(err, test.want) || repository.calls != test.wantCalls {
				t.Fatalf("err=%v calls=%d", err, repository.calls)
			}
			if test.wantCalls == 1 && (repository.targetID != test.targetID || repository.active != test.activate || !repository.expected.Equal(version)) {
				t.Fatal("repository transition arguments")
			}
		})
	}
}

func TestAdminActivationServicePreservesControlledErrors(t *testing.T) {
	for _, want := range []error{ErrAdminUserNotFound, ErrAdminUserStale, ErrAdminUserAlreadyActive, ErrAdminUserAlreadyInactive, ErrLastActiveAdmin} {
		repository := &adminActivationRepositoryStub{err: want}
		err := NewAdminActivationService(repository).Activate(context.Background(), AdminCreateActor{UserID: 1, Role: RoleAdmin}, 2, time.Now())
		if !errors.Is(err, want) {
			t.Fatalf("controlled error lost: %v", want)
		}
	}
}
