package contactcaptcha

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"math/rand"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCreateUsesInjectedRandomSourceAndCanonical256BitID(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	key := bytes.Repeat([]byte{0xa5}, hmacKeyBytes)
	idEntropy := make([]byte, IDBytes)
	for index := range idEntropy {
		idEntropy[index] = byte(index)
	}
	codeEntropy := []byte{0, 1, 2, 3, 4, 5}
	manager := mustManager(t, bytes.NewReader(append(append(key, idEntropy...), codeEntropy...)), func() time.Time { return now }, Lifetime, MaxChallenges)

	challenge, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(challenge.ID)
	if err != nil || len(decoded) != IDBytes || !bytes.Equal(decoded, idEntropy) || base64.RawURLEncoding.EncodeToString(decoded) != challenge.ID {
		t.Fatalf("non-canonical identifier %q decoded=%x err=%v", challenge.ID, decoded, err)
	}
	if challenge.Code != Alphabet[:CodeLength] {
		t.Fatalf("code=%q", challenge.Code)
	}
	if !challenge.ExpiresAt.Equal(now.Add(Lifetime)) {
		t.Fatalf("expires=%s", challenge.ExpiresAt)
	}
}

func TestCreateCodeHasExactLengthAndAlphabet(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	allowed := make(map[rune]bool, len(Alphabet))
	for _, character := range Alphabet {
		allowed[character] = true
	}
	for range 256 {
		challenge, err := manager.Create()
		if err != nil {
			t.Fatal(err)
		}
		if len(challenge.Code) != CodeLength {
			t.Fatalf("code length=%d code=%q", len(challenge.Code), challenge.Code)
		}
		for _, character := range challenge.Code {
			if !allowed[character] {
				t.Fatalf("forbidden character %q in %q", character, challenge.Code)
			}
		}
	}
}

func TestAlphabetMappingHasNoModuloBias(t *testing.T) {
	counts := make([]int, len(Alphabet))
	accepted := 0
	for value := 0; value <= 255; value++ {
		index, ok := unbiasedAlphabetIndex(byte(value))
		if !ok {
			continue
		}
		counts[index]++
		accepted++
	}
	if accepted%len(Alphabet) != 0 {
		t.Fatalf("accepted byte count %d is not divisible by alphabet size %d", accepted, len(Alphabet))
	}
	want := accepted / len(Alphabet)
	for index, count := range counts {
		if count != want {
			t.Fatalf("character %q count=%d want=%d", Alphabet[index], count, want)
		}
	}
}

func TestVerifyAcceptsCorrectCaseInsensitiveTrimmedAnswer(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	challenge := mustCreate(t, manager)
	answer := "  " + strings.ToLower(challenge.Code) + "\t"
	if got := manager.VerifyAndConsume(challenge.ID, answer); got != VerificationValid {
		t.Fatalf("verification=%v", got)
	}
	if got := manager.VerifyAndConsume(challenge.ID, challenge.Code); got != VerificationUnavailable {
		t.Fatalf("replay=%v", got)
	}
}

func TestInteriorWhitespaceIsIncorrectAndConsumesImmediately(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	challenge := mustCreate(t, manager)
	answer := challenge.Code[:3] + " " + challenge.Code[3:]
	if got := manager.VerifyAndConsume(challenge.ID, answer); got != VerificationIncorrect {
		t.Fatalf("verification=%v", got)
	}
	if got := manager.VerifyAndConsume(challenge.ID, challenge.Code); got != VerificationUnavailable {
		t.Fatalf("replay=%v", got)
	}
}

func TestIncorrectAnswerConsumesImmediately(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	challenge := mustCreate(t, manager)
	if got := manager.VerifyAndConsume(challenge.ID, "WRONG2"); got != VerificationIncorrect {
		t.Fatalf("verification=%v", got)
	}
	if got := manager.VerifyAndConsume(challenge.ID, challenge.Code); got != VerificationUnavailable {
		t.Fatalf("replay=%v", got)
	}
}

func TestInvalidateRemovesOnlyTheNamedChallenge(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	invalidated := mustCreate(t, manager)
	retained := mustCreate(t, manager)

	if !manager.Invalidate(invalidated.ID) {
		t.Fatal("stored challenge was not invalidated")
	}
	if manager.Invalidate(invalidated.ID) || manager.Invalidate("malformed") {
		t.Fatal("unknown or malformed challenge reported as invalidated")
	}
	if got := manager.VerifyAndConsume(invalidated.ID, invalidated.Code); got != VerificationUnavailable {
		t.Fatalf("invalidated verification=%v", got)
	}
	if got := manager.VerifyAndConsume(retained.ID, retained.Code); got != VerificationValid {
		t.Fatalf("unrelated verification=%v", got)
	}
}

func TestUnknownAndMalformedIDsAreUnavailable(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	unknown := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0xff}, IDBytes))
	for _, id := range []string{"", "not/base64", unknown + "=", base64.RawURLEncoding.EncodeToString(make([]byte, IDBytes-1)), unknown} {
		if got := manager.VerifyAndConsume(id, "234567"); got != VerificationUnavailable {
			t.Fatalf("id=%q verification=%v", id, got)
		}
	}
}

func TestPublicCaptchaSyntaxValidation(t *testing.T) {
	canonical := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x5a}, IDBytes))
	if !IsCanonicalID(canonical) {
		t.Fatal("canonical ID rejected")
	}
	for _, id := range []string{"", "not/base64", canonical + "=", " " + canonical, base64.RawURLEncoding.EncodeToString(make([]byte, IDBytes-1))} {
		if IsCanonicalID(id) {
			t.Fatalf("invalid ID accepted: %q", id)
		}
	}

	for _, test := range []struct {
		answer     string
		normalized string
		valid      bool
	}{
		{"2a7kqz", "2A7KQZ", true},
		{"  2A7KQZ\t", "2A7KQZ", true},
		{"", "", false},
		{"2A7KQ", "", false},
		{"2A7KQZZ", "", false},
		{"2A7 QZ", "", false},
		{"2A7KQO", "", false},
		{"2A7KQ0", "", false},
	} {
		normalized, valid := NormalizeAnswer(test.answer)
		if normalized != test.normalized || valid != test.valid {
			t.Fatalf("answer=%q normalized=%q valid=%v", test.answer, normalized, valid)
		}
	}
}

func TestTTLBoundaryUsesInjectedClock(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	manager := seededManager(t, func() time.Time { return now }, MaxChallenges)
	beforeBoundary := mustCreate(t, manager)
	now = now.Add(Lifetime - time.Nanosecond)
	if got := manager.VerifyAndConsume(beforeBoundary.ID, beforeBoundary.Code); got != VerificationValid {
		t.Fatalf("before boundary=%v", got)
	}

	atBoundary := mustCreate(t, manager)
	now = atBoundary.ExpiresAt
	if got := manager.VerifyAndConsume(atBoundary.ID, atBoundary.Code); got != VerificationUnavailable {
		t.Fatalf("at boundary=%v", got)
	}
	if len(manager.challenges) != 0 {
		t.Fatalf("expired challenge retained: %d", len(manager.challenges))
	}
}

func TestCreateCleansExpiredEntries(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	manager := seededManager(t, func() time.Time { return now }, 3)
	for range 3 {
		mustCreate(t, manager)
	}
	if _, err := manager.Create(); !errors.Is(err, ErrCapacity) {
		t.Fatalf("capacity error=%v", err)
	}
	now = now.Add(Lifetime)
	if _, err := manager.Create(); err != nil {
		t.Fatalf("capacity was not recovered: %v", err)
	}
	if len(manager.challenges) != 1 {
		t.Fatalf("challenges=%d", len(manager.challenges))
	}
}

func TestDefaultCapacityIsExactlyTenThousand(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	for index := 0; index < MaxChallenges; index++ {
		if _, err := manager.Create(); err != nil {
			t.Fatalf("create %d: %v", index, err)
		}
	}
	if len(manager.challenges) != MaxChallenges {
		t.Fatalf("challenges=%d", len(manager.challenges))
	}
	if _, err := manager.Create(); !errors.Is(err, ErrCapacity) {
		t.Fatalf("overflow error=%v", err)
	}
}

func TestConcurrentVerificationAllowsExactlyOneSuccess(t *testing.T) {
	manager := seededManager(t, time.Now, MaxChallenges)
	challenge := mustCreate(t, manager)
	const workers = 64
	var valid atomic.Int64
	var incorrect atomic.Int64
	var unavailable atomic.Int64
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			switch manager.VerifyAndConsume(challenge.ID, challenge.Code) {
			case VerificationValid:
				valid.Add(1)
			case VerificationIncorrect:
				incorrect.Add(1)
			case VerificationUnavailable:
				unavailable.Add(1)
			}
		}()
	}
	group.Wait()
	if valid.Load() != 1 || incorrect.Load() != 0 || unavailable.Load() != workers-1 {
		t.Fatalf("valid=%d incorrect=%d unavailable=%d", valid.Load(), incorrect.Load(), unavailable.Load())
	}
}

func TestRandomFailuresDoNotStorePartialChallenge(t *testing.T) {
	manager := mustManager(t, bytes.NewReader(make([]byte, hmacKeyBytes)), time.Now, Lifetime, MaxChallenges)
	if _, err := manager.Create(); !errors.Is(err, ErrRandom) {
		t.Fatalf("error=%v", err)
	}
	if len(manager.challenges) != 0 {
		t.Fatalf("partial challenge stored: %d", len(manager.challenges))
	}
}

func seededManager(t *testing.T, now func() time.Time, capacity int) *Manager {
	t.Helper()
	return mustManager(t, rand.New(rand.NewSource(20260930)), now, Lifetime, capacity)
}

func mustManager(t *testing.T, random io.Reader, now func() time.Time, lifetime time.Duration, capacity int) *Manager {
	t.Helper()
	manager, err := newManager(random, now, lifetime, capacity)
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func mustCreate(t *testing.T, manager *Manager) Challenge {
	t.Helper()
	challenge, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}
	return challenge
}
