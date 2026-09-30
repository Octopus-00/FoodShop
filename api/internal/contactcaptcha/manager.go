package contactcaptcha

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

const (
	Alphabet             = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	CodeLength           = 6
	IDBytes              = 32
	Lifetime             = 5 * time.Minute
	MaxChallenges        = 10_000
	hmacKeyBytes         = 32
	maxIDGenerationTries = 8
)

var (
	ErrCapacity = errors.New("contact captcha capacity reached")
	ErrRandom   = errors.New("contact captcha random generation failed")
)

// Challenge exposes the opaque identifier and the short-lived clear code only
// to the caller that will render the image. Manager never retains Code.
type Challenge struct {
	ID        string
	Code      string
	ExpiresAt time.Time
}

type VerificationResult uint8

const (
	VerificationUnavailable VerificationResult = iota
	VerificationIncorrect
	VerificationValid
)

type entry struct {
	answerDigest [sha256.Size]byte
	expiresAt    time.Time
}

// Manager owns an in-process, bounded and one-shot challenge store. A single
// mutex protects the injected random source, the map and every consume action.
type Manager struct {
	mu         sync.Mutex
	random     io.Reader
	now        func() time.Time
	lifetime   time.Duration
	capacity   int
	hmacKey    [hmacKeyBytes]byte
	challenges map[[sha256.Size]byte]entry
}

func NewManager() (*Manager, error) {
	return newManager(rand.Reader, time.Now, Lifetime, MaxChallenges)
}

func newManager(random io.Reader, now func() time.Time, lifetime time.Duration, capacity int) (*Manager, error) {
	if random == nil || now == nil || lifetime <= 0 || capacity <= 0 {
		return nil, errors.New("contact captcha invalid manager configuration")
	}
	manager := &Manager{
		random:     random,
		now:        now,
		lifetime:   lifetime,
		capacity:   capacity,
		challenges: make(map[[sha256.Size]byte]entry),
	}
	if _, err := io.ReadFull(random, manager.hmacKey[:]); err != nil {
		return nil, fmt.Errorf("%w: initialize digest key", ErrRandom)
	}
	return manager, nil
}

func (m *Manager) Create() (Challenge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	m.sweep(now)
	if len(m.challenges) >= m.capacity {
		return Challenge{}, ErrCapacity
	}

	var id string
	var mapKey [sha256.Size]byte
	for range maxIDGenerationTries {
		rawID := make([]byte, IDBytes)
		if _, err := io.ReadFull(m.random, rawID); err != nil {
			return Challenge{}, fmt.Errorf("%w: create identifier", ErrRandom)
		}
		id = base64.RawURLEncoding.EncodeToString(rawID)
		mapKey = sha256.Sum256([]byte(id))
		if _, exists := m.challenges[mapKey]; !exists {
			break
		}
		id = ""
	}
	if id == "" {
		return Challenge{}, fmt.Errorf("%w: repeated identifier collision", ErrRandom)
	}

	codeBytes := make([]byte, CodeLength)
	for index := range codeBytes {
		alphabetIndex, err := m.readAlphabetIndex()
		if err != nil {
			return Challenge{}, fmt.Errorf("%w: create code", ErrRandom)
		}
		codeBytes[index] = Alphabet[alphabetIndex]
	}
	code := string(codeBytes)
	expiresAt := now.Add(m.lifetime)
	m.challenges[mapKey] = entry{answerDigest: m.digest(code), expiresAt: expiresAt}
	return Challenge{ID: id, Code: code, ExpiresAt: expiresAt}, nil
}

// VerifyAndConsume removes a syntactically valid challenge before comparing
// its answer. Correct and incorrect submissions are therefore both one-shot.
func (m *Manager) VerifyAndConsume(id, answer string) VerificationResult {
	mapKey, ok := canonicalIDKey(id)
	if !ok {
		return VerificationUnavailable
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	stored, exists := m.challenges[mapKey]
	if !exists {
		return VerificationUnavailable
	}
	delete(m.challenges, mapKey)
	if now := m.now(); !now.Before(stored.expiresAt) {
		return VerificationUnavailable
	}

	provided := m.digest(normalizeAnswer(answer))
	if hmac.Equal(stored.answerDigest[:], provided[:]) {
		return VerificationValid
	}
	return VerificationIncorrect
}

// Invalidate removes a challenge without attempting verification. The HTTP
// generation boundary uses it when rendering fails after Create stored the
// challenge, so unusable identifiers do not occupy capacity until expiry.
func (m *Manager) Invalidate(id string) bool {
	mapKey, ok := canonicalIDKey(id)
	if !ok {
		return false
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.challenges[mapKey]; !exists {
		return false
	}
	delete(m.challenges, mapKey)
	return true
}

func (m *Manager) readAlphabetIndex() (int, error) {
	var value [1]byte
	for {
		if _, err := io.ReadFull(m.random, value[:]); err != nil {
			return 0, err
		}
		if index, ok := unbiasedAlphabetIndex(value[0]); ok {
			return index, nil
		}
	}
}

func unbiasedAlphabetIndex(value byte) (int, bool) {
	limit := 256 - 256%len(Alphabet)
	if int(value) >= limit {
		return 0, false
	}
	return int(value) % len(Alphabet), true
}

func canonicalIDKey(id string) ([sha256.Size]byte, bool) {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(id)
	if err != nil || len(decoded) != IDBytes || base64.RawURLEncoding.EncodeToString(decoded) != id {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256([]byte(id)), true
}

// IsCanonicalID validates the public identifier format without consulting the
// challenge store or exposing the internal map key.
func IsCanonicalID(id string) bool {
	_, ok := canonicalIDKey(id)
	return ok
}

// NormalizeAnswer applies the public input rules before a caller consumes a
// challenge. Only outer whitespace and ASCII letter case are normalized.
func NormalizeAnswer(answer string) (string, bool) {
	normalized := normalizeAnswer(answer)
	if len(normalized) != CodeLength {
		return "", false
	}
	for index := range len(normalized) {
		if !strings.ContainsRune(Alphabet, rune(normalized[index])) {
			return "", false
		}
	}
	return normalized, true
}

func normalizeAnswer(answer string) string {
	return strings.ToUpper(strings.TrimSpace(answer))
}

func (m *Manager) digest(answer string) [sha256.Size]byte {
	hasher := hmac.New(sha256.New, m.hmacKey[:])
	_, _ = hasher.Write([]byte(answer))
	var digest [sha256.Size]byte
	copy(digest[:], hasher.Sum(nil))
	return digest
}

func (m *Manager) sweep(now time.Time) {
	for key, challenge := range m.challenges {
		if !now.Before(challenge.expiresAt) {
			delete(m.challenges, key)
		}
	}
}
