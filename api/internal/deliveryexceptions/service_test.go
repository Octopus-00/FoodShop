package deliveryexceptions

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type storeDouble struct {
	date      time.Time
	reason    *string
	available bool
	id        int64
	expected  time.Time
	result    Exception
	err       error
}

func (store *storeDouble) List(context.Context) ([]Exception, error) {
	return []Exception{store.result}, store.err
}
func (store *storeDouble) Create(_ context.Context, date time.Time, available bool, reason *string) (Exception, error) {
	store.date = date
	store.available = available
	store.reason = reason
	return store.result, store.err
}
func (store *storeDouble) Update(_ context.Context, id int64, date time.Time, available bool, reason *string, expected time.Time) (Exception, error) {
	store.id = id
	store.date = date
	store.available = available
	store.reason = reason
	store.expected = expected
	return store.result, store.err
}
func (store *storeDouble) Delete(_ context.Context, id int64, expected time.Time) error {
	store.id = id
	store.expected = expected
	return store.err
}

func TestServiceValidatesDateAndUnicodeReason(t *testing.T) {
	valid500 := strings.Repeat("é", 500)
	for _, test := range []struct {
		name, date string
		reason     *string
		wantErr    bool
	}{
		{"valid", "2026-02-28", ptr("  motif  interne  "), false},
		{"five hundred", "2026-12-22", &valid500, false},
		{"impossible", "2026-02-30", nil, true},
		{"timestamp", "2026-02-28T00:00:00Z", nil, true},
		{"outer spaces", " 2026-02-28", nil, true},
		{"too long", "2026-12-22", ptr(strings.Repeat("é", 501)), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &storeDouble{}
			_, err := NewService(store).Create(context.Background(), CreateInput{ExceptionDate: test.date, Available: true, Reason: test.reason})
			if errors.Is(err, ErrInvalidInput) != test.wantErr {
				t.Fatalf("err=%v", err)
			}
			if !test.wantErr && test.reason != nil && store.reason != nil && test.name == "valid" && *store.reason != "motif  interne" {
				t.Fatalf("reason=%q", *store.reason)
			}
		})
	}
}

func TestServiceRejectsInvalidVersionsAndIDs(t *testing.T) {
	service := NewService(&storeDouble{})
	if _, err := service.Update(context.Background(), UpdateInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), DeleteInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}
func ptr(value string) *string { return &value }
