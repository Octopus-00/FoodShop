package ratelimit

import (
	"fmt"
	"sync"
	"sync/atomic"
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

func TestMemoryCleansExpiredKeysAndBoundsActiveKeys(t *testing.T) {
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	limiter := newMemoryWithClock(2, time.Minute, 2, func() time.Time { return now })
	if !limiter.Allow("first") || !limiter.Allow("second") {
		t.Fatal("initial keys rejected")
	}
	if limiter.Allow("third") {
		t.Fatal("new key accepted beyond bounded capacity")
	}
	if len(limiter.hits) != 2 {
		t.Fatal("bounded limiter retained an unexpected number of keys")
	}
	now = now.Add(time.Minute)
	if !limiter.Allow("third") {
		t.Fatal("expired keys were not reclaimed")
	}
	if len(limiter.hits) != 1 {
		t.Fatal("expired keys remain after cleanup")
	}
}

func TestMemoryConcurrentLimitIsExact(t *testing.T) {
	const limit = 17
	limiter := NewMemory(limit, time.Hour)
	var allowed atomic.Int64
	var group sync.WaitGroup
	for index := 0; index < 100; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if limiter.Allow("same-key") {
				allowed.Add(1)
			}
		}()
	}
	group.Wait()
	if got := allowed.Load(); got != limit {
		t.Fatalf("allowed %d concurrent calls, want %d", got, limit)
	}
}

func TestMemoryCapacityRejectsDistinctActiveKeys(t *testing.T) {
	limiter := newMemoryWithClock(1, time.Hour, 8, time.Now)
	for index := 0; index < 8; index++ {
		if !limiter.Allow(fmt.Sprintf("key-%d", index)) {
			t.Fatal("key within capacity rejected")
		}
	}
	if limiter.Allow("overflow") {
		t.Fatal("key beyond capacity accepted")
	}
}
