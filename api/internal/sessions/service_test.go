package sessions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Faux repository : aucune connexion, les arguments reçus restent inspectables.
type sessionRepoDouble struct {
	session               Session
	ctx                   context.Context
	hash                  []byte
	revoked               time.Time
	creates, revokes      int
	err                   error
	record                SessionRecord
	finds                 int
	touches               int
	touchOK               bool
	touchErr              error
	touchCtx              context.Context
	touchHash             []byte
	touchNow, touchCutoff time.Time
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

// FindByTokenHash simule uniquement une lecture et capture contexte et digest.
func (d *sessionRepoDouble) FindByTokenHash(ctx context.Context, hash []byte) (SessionRecord, error) {
	d.finds++
	d.ctx, d.hash = ctx, hash
	return d.record, d.err
}

// Les résultats du Touch sont indépendants du SELECT, pour simuler un état changé.
func (d *sessionRepoDouble) TouchIfValid(ctx context.Context, hash []byte, now, cutoff time.Time) (bool, error) {
	d.touches++
	d.touchCtx, d.touchHash, d.touchNow, d.touchCutoff = ctx, hash, now, cutoff
	return d.touchOK, d.touchErr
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

// Une erreur typée permet de vérifier errors.As en plus de errors.Is.
type validationFailure struct{}

func (*validationFailure) Error() string { return "SENTINEL_PRIVATE_DETAIL" }

func TestServiceValidate(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	raw := bytes.Repeat([]byte{0xff}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256(raw)
	textDigest := sha256.Sum256([]byte(token))
	technical := &validationFailure{}
	// Chaque sous-test part d'une session cohérente puis change une seule condition.
	for _, tc := range []struct {
		name    string
		change  func(*SessionRecord)
		repoErr error
		wantErr error
	}{
		{name: "A_B_valide"},
		{name: "G_absente", repoErr: fmt.Errorf("lookup: %w", ErrSessionNotFound), wantErr: ErrInvalidSession},
		{name: "H_revoquee", change: func(r *SessionRecord) { at := now.Add(time.Hour); r.Session.RevokedAt = &at }, wantErr: ErrInvalidSession},
		{name: "I_avant_expiration", change: func(r *SessionRecord) { r.Session.ExpiresAt = now.Add(time.Nanosecond) }},
		{name: "J_expiration_exacte", change: func(r *SessionRecord) { r.Session.ExpiresAt = now }, wantErr: ErrInvalidSession},
		{name: "expiration_depassee", change: func(r *SessionRecord) { r.Session.ExpiresAt = now.Add(-time.Second) }, wantErr: ErrInvalidSession},
		{name: "K_avant_inactivite", change: func(r *SessionRecord) { r.Session.LastSeenAt = now.Add(-30*time.Minute + time.Nanosecond) }},
		{name: "L_inactivite_exacte", change: func(r *SessionRecord) { r.Session.LastSeenAt = now.Add(-30 * time.Minute) }, wantErr: ErrInvalidSession},
		{name: "inactivite_depassee", change: func(r *SessionRecord) { r.Session.LastSeenAt = now.Add(-31 * time.Minute) }, wantErr: ErrInvalidSession},
		{name: "M_inactif", change: func(r *SessionRecord) { r.UserActive = false }, wantErr: ErrInvalidSession},
		{name: "N_technique", repoErr: technical, wantErr: technical},
		{name: "O_annulation", repoErr: context.Canceled, wantErr: context.Canceled},
		{name: "P_delai", repoErr: context.DeadlineExceeded, wantErr: context.DeadlineExceeded},
		{name: "Q_identite", change: func(r *SessionRecord) { r.Identity.UserID++ }, wantErr: errInconsistentSession},
		{name: "R_expiration_egale_creation", change: func(r *SessionRecord) { r.Session.ExpiresAt = r.Session.CreatedAt }, wantErr: errInconsistentSession},
		{name: "R_expiration_avant_creation", change: func(r *SessionRecord) { r.Session.ExpiresAt = r.Session.CreatedAt.Add(-time.Second) }, wantErr: errInconsistentSession},
		{name: "R_activite_avant_creation", change: func(r *SessionRecord) { r.Session.LastSeenAt = r.Session.CreatedAt.Add(-time.Second) }, wantErr: errInconsistentSession},
		{name: "R_activite_egale_expiration", change: func(r *SessionRecord) { r.Session.LastSeenAt = r.Session.ExpiresAt }, wantErr: errInconsistentSession},
		{name: "R_activite_apres_expiration", change: func(r *SessionRecord) { r.Session.LastSeenAt = r.Session.ExpiresAt.Add(time.Second) }, wantErr: errInconsistentSession},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := SessionRecord{
				Session:    Session{UserID: 42, CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour)},
				Identity:   Identity{UserID: 42, Email: "test@example.invalid", Role: "customer", CustomerType: "individual"},
				UserActive: true,
			}
			if tc.change != nil {
				tc.change(&record)
			}
			db := &sessionRepoDouble{record: record, err: tc.repoErr, touchOK: true}
			clocks := 0
			svc := NewService(db, func() time.Time { clocks++; return now }, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got, err := svc.Validate(ctx, token)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("erreur inattendue : %v", err)
			}
			if tc.wantErr == nil {
				if got != record.Identity {
					t.Fatal("identité incorrecte")
				}
			} else {
				if got != (Identity{}) {
					t.Fatal("identité retournée après échec")
				}
				if tc.wantErr != ErrInvalidSession && errors.Is(err, ErrInvalidSession) {
					t.Fatal("erreur interne convertie en erreur métier")
				}
			}
			if tc.repoErr == technical {
				var cause *validationFailure
				if !errors.As(err, &cause) || cause != technical || err == technical || strings.Contains(err.Error(), technical.Error()) {
					t.Fatal("cause technique perdue ou message sensible exposé")
				}
			}
			if db.finds != 1 || db.ctx != ctx || !bytes.Equal(db.hash, digest[:]) || bytes.Equal(db.hash, textDigest[:]) {
				t.Fatal("lecture/contexte/hash incorrect")
			}
			if clocks != 1 {
				t.Fatal("S: horloge appelée plusieurs fois")
			}
			wantTouches := 0
			if tc.wantErr == nil {
				wantTouches = 1
			}
			if db.touches != wantTouches {
				t.Fatal("Touch appelé avant la fin des contrôles")
			}
			if wantTouches == 1 && (db.touchCtx != ctx || !bytes.Equal(db.touchHash, digest[:]) || db.touchNow != now || db.touchCutoff != now.Add(-30*time.Minute)) {
				t.Fatal("contexte, hash, instant ou cutoff du Touch incorrect")
			}
			if db.creates != 0 || db.revokes != 0 || !reflect.DeepEqual(db.record, record) {
				t.Fatal("Create/Revoke inattendu ou projection modifiée")
			}
		})
	}
}

func TestServiceValidateInvalidTokens(t *testing.T) {
	valid := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	// C-F : alphabet, padding, tailles décodées, bits non canoniques et retours ligne.
	for _, token := range []string{"", strings.Repeat("!", 43), valid + "=",
		base64.RawURLEncoding.EncodeToString(make([]byte, 31)),
		base64.RawURLEncoding.EncodeToString(make([]byte, 33)),
		valid[:42] + "B", valid[:42] + "\n", strings.Repeat("x", 10000)} {
		db := &sessionRepoDouble{}
		clocks := 0
		svc := NewService(db, func() time.Time { clocks++; return time.Time{} }, nil)
		got, err := svc.Validate(context.Background(), token)
		if err != ErrInvalidSession || got != (Identity{}) {
			t.Fatal("token invalide accepté")
		}
		if db.finds != 0 || db.creates != 0 || db.revokes != 0 || db.touches != 0 {
			t.Fatal("repository appelé pour token invalide")
		}
		if clocks != 1 {
			t.Fatal("S: un instant attendu par validation")
		}
	}
}

func TestServiceValidateTouchResults(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	raw := bytes.Repeat([]byte{1}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256(raw)
	technical := &validationFailure{}
	// Les refus simulent une ligne devenue inéligible entre SELECT et UPDATE.
	// Ils ne prétendent pas reproduire les verrous ou snapshots de PostgreSQL.
	for _, tc := range []struct {
		name      string
		ok        bool
		err, want error
	}{
		{"activite_actualisee", true, nil, nil},
		{"activite_deja_avancee", true, nil, nil},
		{"revoquee_entre_lectures", false, nil, ErrInvalidSession},
		{"compte_desactive", false, nil, ErrInvalidSession},
		{"inactivite_refusee", false, nil, ErrInvalidSession},
		{"erreur_sql", false, technical, technical},
		{"annulation", false, context.Canceled, context.Canceled},
		{"delai", false, context.DeadlineExceeded, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &sessionRepoDouble{record: SessionRecord{
				Session:  Session{UserID: 42, CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour)},
				Identity: Identity{UserID: 42, Email: "test@example.invalid"}, UserActive: true,
			}, touchOK: tc.ok, touchErr: tc.err}
			clocks := 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got, err := NewService(db, func() time.Time { clocks++; return now }, nil).Validate(ctx, token)
			if !errors.Is(err, tc.want) {
				t.Fatal("résultat Touch mal traduit")
			}
			if tc.want == nil && got != db.record.Identity {
				t.Fatal("identité perdue")
			}
			if tc.want != nil && got != (Identity{}) {
				t.Fatal("identité retournée après échec")
			}
			if tc.err != nil && (errors.Is(err, ErrInvalidSession) || err == tc.err) {
				t.Fatal("erreur technique mal encapsulée")
			}
			if tc.err == technical {
				var cause *validationFailure
				if !errors.As(err, &cause) || cause != technical || strings.Contains(err.Error(), technical.Error()) {
					t.Fatal("cause perdue ou sensible exposé")
				}
			}
			if clocks != 1 || db.finds != 1 || db.touches != 1 || db.touchCtx != ctx || !bytes.Equal(db.touchHash, hash[:]) || db.touchNow != now || db.touchCutoff != now.Add(-30*time.Minute) {
				t.Fatal("appels ou arguments incorrects")
			}
			if db.creates != 0 || db.revokes != 0 {
				t.Fatal("écriture inattendue")
			}
		})
	}
}
