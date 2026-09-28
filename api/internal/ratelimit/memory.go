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

// Memory est un limiteur local à une instance du serveur. Son mutex rend la
// décision et l'enregistrement d'un hit atomiques dans ce processus ; plusieurs
// instances n'additionnent pas leurs compteurs sans infrastructure partagée.
type Memory struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	maxKeys   int
	hits      map[[32]byte][]time.Time
	now       func() time.Time
	lastSweep time.Time
}

const defaultMaxKeys = 10_000

func NewMemory(limit int, window time.Duration) *Memory {
	return NewMemoryWithClock(limit, window, time.Now)
}

func NewMemoryWithClock(limit int, window time.Duration, now func() time.Time) *Memory {
	return newMemoryWithClock(limit, window, defaultMaxKeys, now)
}

func (l *Memory) Allow(key string) bool {
	// Le map n'expose pas la clé applicative brute. Lowercase regroupe les clés
	// insensibles à la casse que les appelants lui confient déjà canoniques.
	sum := sha256.Sum256([]byte(strings.ToLower(key)))
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.limit <= 0 || l.maxKeys <= 0 {
		return false
	}
	if l.lastSweep.IsZero() || now.Before(l.lastSweep) || now.Sub(l.lastSweep) >= l.window {
		l.sweep(now)
		l.lastSweep = now
	}
	// activeHits retire les timestamps hors de la fenêtre glissante. Le mutex
	// couvre nettoyage, contrôle du quota et append : deux appels concurrents ne
	// peuvent pas consommer la même dernière place.
	values := activeHits(l.hits[sum], now, l.window)
	if len(values) >= l.limit {
		l.hits[sum] = values
		return false
	}
	if len(values) == 0 {
		delete(l.hits, sum)
		if len(l.hits) >= l.maxKeys {
			l.sweep(now)
		}
		if len(l.hits) >= l.maxKeys {
			// La capacité bornée évite qu'une rotation de clés transforme le
			// limiteur lui-même en vecteur d'épuisement mémoire. À saturation,
			// une clé inconnue échoue de façon sûre jusqu'à expiration d'une entrée.
			return false
		}
	}
	l.hits[sum] = append(values, now)
	return true
}

func newMemoryWithClock(limit int, window time.Duration, maxKeys int, now func() time.Time) *Memory {
	return &Memory{limit: limit, window: window, maxKeys: maxKeys, hits: make(map[[32]byte][]time.Time), now: now}
}

func (l *Memory) sweep(now time.Time) {
	for key, values := range l.hits {
		values = activeHits(values, now, l.window)
		if len(values) == 0 {
			delete(l.hits, key)
			continue
		}
		l.hits[key] = values
	}
}

func activeHits(values []time.Time, now time.Time, window time.Duration) []time.Time {
	active := values[:0]
	for _, at := range values {
		if now.Sub(at) < window {
			active = append(active, at)
		}
	}
	return active
}
