package sessions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Faux repository : aucune connexion, les arguments reçus restent inspectables.
type sessionRepoDouble struct {
	session          Session
	ctx              context.Context
	hash             []byte
	revoked          time.Time
	creates, revokes int
	err              error
}

func (d *sessionRepoDouble) Create(ctx context.Context, s Session) error {
	d.creates++
	d.ctx = ctx
	d.session = s
	return d.err
}
func (d *sessionRepoDouble) RevokeByTokenHash(ctx context.Context, h []byte, at time.Time) error {
	d.revokes++
	d.ctx = ctx
	d.hash = h
	d.revoked = at
	return d.err
}

var _ SessionRepository = (*Repository)(nil)

func TestServiceCreate(t *testing.T) {
	// Des octets distincts et une horloge fixe rendent les attentes exactes.
	// Ce lecteur remplace crypto/rand UNIQUEMENT dans les tests.
	token, csrf := bytes.Repeat([]byte{0x41}, 32), bytes.Repeat([]byte{0x42}, 32)
	db := &sessionRepoDouble{}
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	clockCalls := 0
	svc := NewService(db, func() time.Time { clockCalls++; return now }, bytes.NewReader(append(token, csrf...)))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got, err := svc.Create(ctx, 42)
	if err != nil {
		t.Fatal("A: création refusée")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(got.Token)
	if err != nil || !bytes.Equal(raw, token) || len(raw) != 32 {
		t.Fatal("A/B: token incorrect")
	}
	csrfRaw, err := base64.RawURLEncoding.Strict().DecodeString(got.CSRFToken)
	if err != nil || !bytes.Equal(csrfRaw, csrf) || got.Token == got.CSRFToken {
		t.Fatal("D/V: secret CSRF incorrect")
	}
	// C/E : comparaison explicite aux SHA des octets et non à ceux du texte base64.
	wantToken, wantCSRF := sha256.Sum256(token), sha256.Sum256(csrf)
	wrong := sha256.Sum256([]byte(got.Token))
	if !bytes.Equal(db.session.TokenHash, wantToken[:]) || bytes.Equal(db.session.TokenHash, wrong[:]) || !bytes.Equal(db.session.CSRFTokenHash, wantCSRF[:]) {
		t.Fatal("C/E: convention SHA-256 incorrecte")
	}
	if !db.session.CreatedAt.Equal(now) || !db.session.LastSeenAt.Equal(now) || clockCalls != 1 {
		t.Fatal("F: instant incorrect")
	}
	if !db.session.ExpiresAt.Equal(now.Add(8*time.Hour)) || !got.ExpiresAt.Equal(db.session.ExpiresAt) {
		t.Fatal("G: expiration incorrecte")
	}
	if db.session.UserID != 42 || db.ctx != ctx || db.creates != 1 || db.session.RevokedAt != nil {
		t.Fatal("H/I: persistance incorrecte")
	}
}

type failingRandom struct{ err error }

func (r failingRandom) Read([]byte) (int, error) { return 0, r.err }

func TestServiceCreateFailures(t *testing.T) {
	sensitive := errors.New("SENTINEL_SECRET_PARTIAL_RANDOM")
	for _, tc := range []struct {
		name    string
		random  io.Reader
		repoErr error
		calls   int
	}{
		{"J_repository", bytes.NewReader(bytes.Repeat([]byte{1}, 64)), sensitive, 1},
		{"K_session_random", io.MultiReader(bytes.NewReader([]byte{1, 2}), failingRandom{sensitive}), nil, 0},
		{"L_csrf_random", io.MultiReader(bytes.NewReader(bytes.Repeat([]byte{1}, 34)), failingRandom{sensitive}), nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &sessionRepoDouble{err: tc.repoErr}
			got, err := NewService(db, func() time.Time { return time.Time{} }, tc.random).Create(context.Background(), 42)
			if got != (CreatedSession{}) || !errors.Is(err, sensitive) || err == sensitive || db.creates != tc.calls {
				t.Fatal("J/K/L: gestion d'échec incorrecte")
			}
			if strings.Contains(err.Error(), sensitive.Error()) {
				t.Fatal("T: secret exposé")
			}
		})
	}
}

func TestServiceRevoke(t *testing.T) {
	raw := bytes.Repeat([]byte{0xff}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	want := sha256.Sum256(raw)
	now := time.Date(2026, 9, 3, 13, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, failure := range []bool{false, true} {
		cause := errors.New(token)
		db := &sessionRepoDouble{}
		if failure {
			db.err = cause
		}
		clocks := 0
		err := NewService(db, func() time.Time { clocks++; return now }, nil).Revoke(ctx, token)
		if !bytes.Equal(db.hash, want[:]) || db.ctx != ctx || !db.revoked.Equal(now) || clocks != 1 || db.revokes != 1 {
			t.Fatal("M/N/O: révocation incorrecte")
		}
		if failure {
			if !errors.Is(err, cause) || err == cause || strings.Contains(err.Error(), token) {
				t.Fatal("S/T: erreur incorrecte")
			}
		} else if err != nil {
			t.Fatal("révocation refusée")
		}
	}
}

func TestServiceInvalidTokens(t *testing.T) {
	valid := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	for _, token := range []string{"", "!", strings.Repeat("!", 43), valid + "=", valid + "\n", valid[:42] + "B",
		base64.RawURLEncoding.EncodeToString(make([]byte, 31)), base64.RawURLEncoding.EncodeToString(make([]byte, 33)), strings.Repeat("x", 10000)} {
		db := &sessionRepoDouble{}
		svc := NewService(db, func() time.Time { t.Fatal("horloge appelée pour token invalide"); return time.Time{} }, nil)
		if err := svc.Revoke(context.Background(), token); err != ErrInvalidSessionToken {
			t.Fatal("P/Q: erreur attendue absente")
		}
		if db.revokes != 0 {
			t.Fatal("R: repository appelé")
		}
	}
}

func TestCreatedSessionNoJSONTags(t *testing.T) {
	// U : absence de contrat JSON. Cela n'interdit pas json.Marshal : ne pas l'utiliser.
	typ := reflect.TypeOf(CreatedSession{})
	for i := 0; i < typ.NumField(); i++ {
		if _, ok := typ.Field(i).Tag.Lookup("json"); ok {
			t.Fatal("tag JSON inattendu")
		}
	}
}
