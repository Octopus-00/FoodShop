package ratelimit

import (
	"testing"
	"time"
)

func TestMemoryWindowAndHashedCaseInsensitiveKey(t *testing.T) {
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	limiter := NewMemoryWithClock(2, time.Minute, func() time.Time { return now })
	if !limiter.Allow("User@Example.invalid") || !limiter.Allow("user@example.invalid") {
		t.Fatal("requests below limit rejected")
	}
	if limiter.Allow("USER@EXAMPLE.INVALID") {
		t.Fatal("case-insensitive limit bypassed")
	}
	now = now.Add(time.Minute)
	if !limiter.Allow("user@example.invalid") {
		t.Fatal("request rejected after window elapsed")
	}
}
