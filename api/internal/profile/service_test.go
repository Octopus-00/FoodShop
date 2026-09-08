package profile

import (
	"context"
	"errors"
	"testing"
)

type readerStub struct {
	calls int
	id    int64
	value Profile
	err   error
}

func (r *readerStub) FindByUserID(_ context.Context, id int64) (Profile, error) {
	r.calls++
	r.id = id
	return r.value, r.err
}

func TestServiceReturnsIndividualProfile(t *testing.T) {
	want := Profile{FirstName: "Ada", LastName: "Lovelace", Email: "Ada@Example.invalid"}
	reader := &readerStub{value: want}
	got, err := NewService(reader).Get(context.Background(), Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"})
	if err != nil || got != want || reader.calls != 1 || reader.id != 42 {
		t.Fatalf("got=%#v err=%v calls=%d id=%d", got, err, reader.calls, reader.id)
	}
}

func TestServiceRefusesOtherActorsBeforeRepository(t *testing.T) {
	identities := []Identity{
		{UserID: 42, Role: "USER", CustomerType: "COMPANY"},
		{UserID: 42, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"},
		{UserID: 42, Role: "ADMIN", CustomerType: "INDIVIDUAL"},
		{UserID: 0, Role: "USER", CustomerType: "INDIVIDUAL"},
	}
	for _, identity := range identities {
		reader := &readerStub{}
		if _, err := NewService(reader).Get(context.Background(), identity); !errors.Is(err, ErrForbidden) {
			t.Fatalf("identity=%#v error=%v", identity, err)
		}
		if reader.calls != 0 {
			t.Fatalf("repository called for %#v", identity)
		}
	}
}

func TestServicePreservesNotFoundAndWrapsTechnicalFailure(t *testing.T) {
	identity := Identity{UserID: 42, Role: "USER", CustomerType: "INDIVIDUAL"}
	if _, err := NewService(&readerStub{err: ErrNotFound}).Get(context.Background(), identity); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not found = %v", err)
	}
	private := errors.New("private")
	if _, err := NewService(&readerStub{err: private}).Get(context.Background(), identity); err == nil || !errors.Is(err, private) {
		t.Fatalf("technical error = %v", err)
	}
}
