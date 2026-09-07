package dashboard

import (
	"context"
	"errors"
	"testing"
	"time"
)

type readerStub struct {
	result Dashboard
	err    error
	now    time.Time
}

func (stub *readerStub) Load(_ context.Context, now time.Time) (Dashboard, error) {
	stub.now = now
	return stub.result, stub.err
}

func TestServiceUsesOneLogicalInstantAndPropagatesErrors(t *testing.T) {
	want := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	reader := &readerStub{result: Dashboard{Summary: Summary{PendingOrders: 2}}}
	service := NewService(reader)
	service.now = func() time.Time { return want }
	result, err := service.Get(context.Background())
	if err != nil || result.Summary.PendingOrders != 2 || reader.now != want {
		t.Fatalf("result=%+v now=%v err=%v", result, reader.now, err)
	}
	private := errors.New("private")
	reader.err = private
	if _, err = service.Get(context.Background()); !errors.Is(err, private) {
		t.Fatalf("err=%v", err)
	}
}
