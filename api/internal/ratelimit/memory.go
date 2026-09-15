package ratelimit

import (
	"crypto/sha256"
	"strings"
	"sync"
	"time"
)

type Limiter interface {
	Allow(string) bool
}

type Memory struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[[32]byte][]time.Time
	now    func() time.Time
}

func NewMemory(limit int, window time.Duration) *Memory {
	return NewMemoryWithClock(limit, window, time.Now)
}

func NewMemoryWithClock(limit int, window time.Duration, now func() time.Time) *Memory {
	return &Memory{limit: limit, window: window, hits: make(map[[32]byte][]time.Time), now: now}
}

func (l *Memory) Allow(key string) bool {
	sum := sha256.Sum256([]byte(strings.ToLower(key)))
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	values := l.hits[sum][:0]
	for _, at := range l.hits[sum] {
		if now.Sub(at) < l.window {
			values = append(values, at)
		}
	}
	if len(values) >= l.limit {
		l.hits[sum] = values
		return false
	}
	l.hits[sum] = append(values, now)
	return true
}
