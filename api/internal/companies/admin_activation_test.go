package companies

import (
	"context"
	"errors"
	"testing"
	"time"
)

type activationRepositoryStub struct {
	calls    int
	id       int64
	expected time.Time
	active   bool
	err      error
}

func (s *activationRepositoryStub) SetCompanyActive(_ context.Context, id int64, expected time.Time, active bool) error {
	s.calls++
	s.id, s.expected, s.active = id, expected, active
	return s.err
}

func TestActivationServiceAuthorizationAndTransitions(t *testing.T) {
	version := time.Now().UTC()
	for _, test := range []struct {
		name      string
		actor     AdminActor
		id        int64
		expected  time.Time
		active    bool
		want      error
		wantCalls int
	}{
		{"non_admin", AdminActor{UserID: 2, Role: "USER"}, 3, version, false, ErrCompanyCreationForbidden, 0},
		{"invalid_id", AdminActor{UserID: 1, Role: "ADMIN"}, 0, version, false, ErrInvalidCompany, 0},
		{"missing_version", AdminActor{UserID: 1, Role: "ADMIN"}, 3, time.Time{}, true, ErrInvalidCompany, 0},
		{"deactivate", AdminActor{UserID: 1, Role: "ADMIN"}, 3, version, false, nil, 1},
		{"activate", AdminActor{UserID: 1, Role: "ADMIN"}, 3, version, true, nil, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &activationRepositoryStub{}
			service := NewActivationService(repository)
			var err error
			if test.active {
				err = service.Activate(context.Background(), test.actor, test.id, test.expected)
			} else {
				err = service.Deactivate(context.Background(), test.actor, test.id, test.expected)
			}
			if !errors.Is(err, test.want) || repository.calls != test.wantCalls {
				t.Fatalf("err=%v calls=%d", err, repository.calls)
			}
			if test.wantCalls == 1 && (repository.id != test.id || repository.active != test.active || !repository.expected.Equal(version)) {
				t.Fatal("repository transition arguments")
			}
		})
	}
}

func TestActivationServicePreservesControlledErrors(t *testing.T) {
	for _, want := range []error{ErrCompanyNotFound, ErrCompanyStale, ErrCompanyAlreadyActive, ErrCompanyAlreadyInactive} {
		repository := &activationRepositoryStub{err: want}
		err := NewActivationService(repository).Activate(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, 2, time.Now())
		if !errors.Is(err, want) {
			t.Fatalf("controlled error lost: %v", want)
		}
	}
}
