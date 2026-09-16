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
	session                                Session
	ctx                                    context.Context
	hash                                   []byte
	revoked                                time.Time
	creates, revokes                       int
	err                                    error
	record                                 SessionRecord
	findRecords                            []SessionRecord
	findErrors                             []error
	finds                                  int
	touches                                int
	touchOK                                bool
	touchErr                               error
	touchCtx                               context.Context
	touchHash                              []byte
	touchNow, touchIdleCutoff, touchCutoff time.Time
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
	index := d.finds
	d.finds++
	d.ctx, d.hash = ctx, hash
	if index < len(d.findRecords) {
		var err error
		if index < len(d.findErrors) {
			err = d.findErrors[index]
		}
		return d.findRecords[index], err
	}
	return d.record, d.err
}

// Les résultats du Touch sont indépendants du SELECT, pour simuler un état changé.
func (d *sessionRepoDouble) TouchIfValid(ctx context.Context, hash []byte, now, idleCutoff, touchCutoff time.Time) (bool, error) {
	d.touches++
	d.touchCtx, d.touchHash, d.touchNow = ctx, hash, now
	d.touchIdleCutoff, d.touchCutoff = idleCutoff, touchCutoff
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
		{name: "creation_future", change: func(r *SessionRecord) {
			r.Session.CreatedAt = now.Add(time.Nanosecond)
			r.Session.LastSeenAt = r.Session.CreatedAt
		}, wantErr: ErrInvalidSession},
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
			if wantTouches == 1 && (db.touchCtx != ctx || !bytes.Equal(db.touchHash, digest[:]) || db.touchNow != now || db.touchIdleCutoff != now.Add(-30*time.Minute) || db.touchCutoff != now.Add(-30*time.Second)) {
				t.Fatal("contexte, hash, instant ou cutoff du Touch incorrect")
			}
			if db.creates != 0 || db.revokes != 0 || !reflect.DeepEqual(db.record, record) {
				t.Fatal("Create/Revoke inattendu ou projection modifiée")
			}
		})
	}
}

func TestServiceValidateTouchIntervalBoundaries(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	raw := bytes.Repeat([]byte{0x31}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	for _, test := range []struct {
		name      string
		lastSeen  time.Time
		wantTouch int
	}{
		{name: "recent_29_999999999_seconds", lastSeen: now.Add(-30*time.Second + time.Nanosecond)},
		{name: "boundary_30_seconds", lastSeen: now.Add(-30 * time.Second), wantTouch: 1},
		{name: "older_than_30_seconds", lastSeen: now.Add(-30*time.Second - time.Nanosecond), wantTouch: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			record := SessionRecord{
				Session:  Session{UserID: 42, CreatedAt: now.Add(-time.Hour), LastSeenAt: test.lastSeen, ExpiresAt: now.Add(time.Hour)},
				Identity: Identity{UserID: 42, Email: "test@example.invalid"}, UserActive: true,
			}
			repo := &sessionRepoDouble{record: record, touchOK: true}
			clocks := 0
			got, err := NewService(repo, func() time.Time { clocks++; return now }, nil).Validate(context.Background(), token)
			if err != nil || got != record.Identity || clocks != 1 || repo.finds != 1 || repo.touches != test.wantTouch {
				t.Fatalf("frontière touch incorrecte: err=%v finds=%d touches=%d", err, repo.finds, repo.touches)
			}
		})
	}
}

func TestServiceValidateRecentSessionSkipsAllTouches(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	raw := bytes.Repeat([]byte{0x32}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	record := SessionRecord{
		Session:  Session{UserID: 42, CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-10 * time.Second), ExpiresAt: now.Add(time.Hour)},
		Identity: Identity{UserID: 42, Email: "test@example.invalid"}, UserActive: true,
	}
	repo := &sessionRepoDouble{record: record}
	clockCalls := 0
	service := NewService(repo, func() time.Time { clockCalls++; return now }, nil)
	for range 20 {
		if got, err := service.Validate(context.Background(), token); err != nil || got != record.Identity {
			t.Fatal("session récente refusée")
		}
	}
	if repo.finds != 20 || repo.touches != 0 || clockCalls != 20 {
		t.Fatalf("chemin récent inattendu: finds=%d touches=%d clocks=%d", repo.finds, repo.touches, clockCalls)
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
	initial := SessionRecord{
		Session:  Session{UserID: 42, CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour)},
		Identity: Identity{UserID: 42, Email: "initial@example.invalid"}, UserActive: true,
	}
	recent := initial
	recent.Session.LastSeenAt = now
	recent.Identity.Email = "latest@example.invalid"
	revoked := recent
	revoked.Session.RevokedAt = &now
	inactive := recent
	inactive.UserActive = false
	stale := initial
	inconsistent := recent
	inconsistent.Identity.UserID++
	for _, tc := range []struct {
		name         string
		touchOK      bool
		touchErr     error
		reread       *SessionRecord
		rereadErr    error
		want         error
		wantFinds    int
		wantIdentity Identity
	}{
		{name: "activite_actualisee", touchOK: true, wantFinds: 1, wantIdentity: initial.Identity},
		{name: "course_gagnee_par_autre_requete", reread: &recent, wantFinds: 2, wantIdentity: recent.Identity},
		{name: "revoquee_avant_relecture", reread: &revoked, want: ErrInvalidSession, wantFinds: 2},
		{name: "compte_desactive_avant_relecture", reread: &inactive, want: ErrInvalidSession, wantFinds: 2},
		{name: "activite_toujours_ancienne", reread: &stale, want: ErrInvalidSession, wantFinds: 2},
		{name: "relecture_incoherente", reread: &inconsistent, want: errInconsistentSession, wantFinds: 2},
		{name: "relecture_absente", rereadErr: ErrSessionNotFound, want: ErrInvalidSession, wantFinds: 2},
		{name: "relecture_technique", rereadErr: technical, want: technical, wantFinds: 2},
		{name: "erreur_sql", touchErr: technical, want: technical, wantFinds: 1},
		{name: "annulation", touchErr: context.Canceled, want: context.Canceled, wantFinds: 1},
		{name: "delai", touchErr: context.DeadlineExceeded, want: context.DeadlineExceeded, wantFinds: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := []SessionRecord{initial}
			findErrors := []error{nil}
			if tc.reread != nil || tc.rereadErr != nil {
				if tc.reread != nil {
					records = append(records, *tc.reread)
				} else {
					records = append(records, SessionRecord{})
				}
				findErrors = append(findErrors, tc.rereadErr)
			}
			db := &sessionRepoDouble{findRecords: records, findErrors: findErrors, touchOK: tc.touchOK, touchErr: tc.touchErr}
			clocks := 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got, err := NewService(db, func() time.Time { clocks++; return now }, nil).Validate(ctx, token)
			if !errors.Is(err, tc.want) {
				t.Fatal("résultat Touch mal traduit")
			}
			if tc.want == nil && got != tc.wantIdentity {
				t.Fatal("identité perdue")
			}
			if tc.want != nil && got != (Identity{}) {
				t.Fatal("identité retournée après échec")
			}
			if (tc.touchErr != nil || tc.rereadErr != nil) && tc.want != ErrInvalidSession && (errors.Is(err, ErrInvalidSession) || err == tc.want) {
				t.Fatal("erreur technique mal encapsulée")
			}
			if tc.want == technical {
				var cause *validationFailure
				if !errors.As(err, &cause) || cause != technical || strings.Contains(err.Error(), technical.Error()) {
					t.Fatal("cause perdue ou sensible exposé")
				}
			}
			if clocks != 1 || db.finds != tc.wantFinds || db.touches != 1 || db.touchCtx != ctx || !bytes.Equal(db.touchHash, hash[:]) || db.touchNow != now || db.touchIdleCutoff != now.Add(-30*time.Minute) || db.touchCutoff != now.Add(-30*time.Second) {
				t.Fatal("appels ou arguments incorrects")
			}
			if db.creates != 0 || db.revokes != 0 {
				t.Fatal("écriture inattendue")
			}
		})
	}
}

// Cette enveloppe réutilise le double existant et observe l'ordre des appels.
// La vérification CSRF réelle n'est jamais remplacée par un mock.
type csrfValidationRepo struct {
	*sessionRepoDouble
	events *[]string
}

func (d *csrfValidationRepo) FindByTokenHash(ctx context.Context, hash []byte) (SessionRecord, error) {
	*d.events = append(*d.events, "find")
	return d.sessionRepoDouble.FindByTokenHash(ctx, hash)
}

func (d *csrfValidationRepo) TouchIfValid(ctx context.Context, hash []byte, now, idleCutoff, touchCutoff time.Time) (bool, error) {
	*d.events = append(*d.events, "touch")
	return d.sessionRepoDouble.TouchIfValid(ctx, hash, now, idleCutoff, touchCutoff)
}

func TestServiceValidateWithCSRF(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 123, time.UTC)
	sessionRaw := bytes.Repeat([]byte{0x41}, 32)
	sessionToken := base64.RawURLEncoding.EncodeToString(sessionRaw)
	sessionHash := sha256.Sum256(sessionRaw)
	csrfRaw := bytes.Repeat([]byte{0x42}, 32)
	csrfToken := base64.RawURLEncoding.EncodeToString(csrfRaw)
	csrfHash := sha256.Sum256(csrfRaw)
	otherToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x43}, 32))
	technical := &validationFailure{}
	for _, tc := range []struct {
		name                       string
		sessionToken, csrfToken    string
		change                     func(*SessionRecord)
		findErr, touchErr, wantErr error
		touchOK                    bool
		finds, touches             int
	}{
		{name: "A_valid", sessionToken: sessionToken, csrfToken: csrfToken, touchOK: true, finds: 1, touches: 1},
		// Au niveau service, absent et vide sont tous deux représentés par "".
		{name: "B_C_absent_empty", sessionToken: sessionToken, finds: 1, wantErr: ErrInvalidCSRFToken},
		{name: "D_malformed", sessionToken: sessionToken, csrfToken: "!", finds: 1, wantErr: ErrInvalidCSRFToken},
		{name: "E_wrong_secret", sessionToken: sessionToken, csrfToken: otherToken, finds: 1, wantErr: ErrInvalidCSRFToken},
		{name: "F_other_session", sessionToken: sessionToken, csrfToken: otherToken, finds: 1, wantErr: ErrInvalidCSRFToken},
		{name: "G_nil_hash", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.CSRFTokenHash = nil }, finds: 1, wantErr: errInvalidCSRFHash},
		{name: "H_short_hash", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.CSRFTokenHash = make([]byte, 31) }, finds: 1, wantErr: errInvalidCSRFHash},
		{name: "I_long_hash", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.CSRFTokenHash = make([]byte, 33) }, finds: 1, wantErr: errInvalidCSRFHash},
		{name: "J_malformed_session", sessionToken: "!", csrfToken: "!", wantErr: ErrInvalidSession},
		{name: "K_unknown", sessionToken: sessionToken, csrfToken: "!", findErr: fmt.Errorf("lookup: %w", ErrSessionNotFound), finds: 1, wantErr: ErrInvalidSession},
		{name: "L_expired", sessionToken: sessionToken, csrfToken: "!", change: func(r *SessionRecord) { r.Session.ExpiresAt = now }, finds: 1, wantErr: ErrInvalidSession},
		{name: "M_idle", sessionToken: sessionToken, csrfToken: "!", change: func(r *SessionRecord) { r.Session.LastSeenAt = now.Add(-30 * time.Minute) }, finds: 1, wantErr: ErrInvalidSession},
		{name: "N_revoked", sessionToken: sessionToken, csrfToken: "!", change: func(r *SessionRecord) { r.Session.RevokedAt = &now }, finds: 1, wantErr: ErrInvalidSession},
		{name: "O_user_inactive", sessionToken: sessionToken, csrfToken: "!", change: func(r *SessionRecord) { r.UserActive = false }, finds: 1, wantErr: ErrInvalidSession},
		{name: "P_find_error", sessionToken: sessionToken, csrfToken: "!", findErr: technical, finds: 1, wantErr: technical},
		{name: "Q_concurrent_change", sessionToken: sessionToken, csrfToken: csrfToken, finds: 2, touches: 1, wantErr: ErrInvalidSession},
		{name: "R_touch_error", sessionToken: sessionToken, csrfToken: csrfToken, finds: 1, touches: 1, touchErr: technical, wantErr: technical},
		{name: "inconsistent_session_before_csrf", sessionToken: sessionToken, csrfToken: "!", change: func(r *SessionRecord) { r.Identity.UserID++ }, finds: 1, wantErr: errInconsistentSession},
		{name: "inactive_before_invalid_hash", sessionToken: sessionToken, change: func(r *SessionRecord) { r.UserActive = false; r.Session.CSRFTokenHash = nil }, finds: 1, wantErr: ErrInvalidSession},
		{name: "find_cancelled", sessionToken: sessionToken, findErr: context.Canceled, finds: 1, wantErr: context.Canceled},
		{name: "touch_deadline", sessionToken: sessionToken, csrfToken: csrfToken, touchErr: context.DeadlineExceeded, finds: 1, touches: 1, wantErr: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := SessionRecord{
				Session:  Session{UserID: 42, CSRFTokenHash: bytes.Clone(csrfHash[:]), CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour)},
				Identity: Identity{UserID: 42, Email: "test@example.invalid", Role: "USER", CustomerType: "INDIVIDUAL"}, UserActive: true,
			}
			if tc.change != nil {
				tc.change(&record)
			}
			db := &sessionRepoDouble{record: record, err: tc.findErr, touchErr: tc.touchErr, touchOK: tc.touchOK}
			events := []string{}
			repo := &csrfValidationRepo{sessionRepoDouble: db, events: &events}
			clocks := 0
			svc := NewService(repo, func() time.Time {
				clocks++
				events = append(events, "clock")
				return now.Add(time.Duration(clocks-1) * 24 * time.Hour)
			}, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got, err := svc.ValidateWithCSRF(ctx, tc.sessionToken, tc.csrfToken)
			if !errors.Is(err, tc.wantErr) {
				t.Fatal("erreur ou priorité incorrecte")
			}
			if tc.wantErr == nil {
				if got != record.Identity {
					t.Fatal("identité incorrecte")
				}
			} else if got != (Identity{}) {
				t.Fatal("identité retournée après échec")
			}
			if tc.wantErr != nil && tc.wantErr != ErrInvalidSession && tc.wantErr != ErrInvalidCSRFToken {
				if err == tc.wantErr || errors.Is(err, ErrInvalidSession) || errors.Is(err, ErrInvalidCSRFToken) {
					t.Fatal("erreur technique non encapsulée ou convertie")
				}
			}
			if tc.wantErr == technical {
				var cause *validationFailure
				if !errors.As(err, &cause) || cause != technical {
					t.Fatal("cause typée perdue")
				}
			}
			if err != nil {
				for _, secret := range []string{sessionToken, csrfToken, otherToken, string(csrfHash[:]), fmt.Sprintf("%x", csrfHash), technical.Error()} {
					if strings.Contains(err.Error(), secret) {
						t.Fatal("donnée sensible exposée")
					}
				}
			}
			wantEvents := []string{"clock"}
			if tc.finds >= 1 {
				wantEvents = append(wantEvents, "find")
			}
			if tc.touches == 1 {
				wantEvents = append(wantEvents, "touch")
			}
			if tc.finds == 2 {
				wantEvents = append(wantEvents, "find")
			}
			if clocks != 1 || !reflect.DeepEqual(events, wantEvents) || db.finds != tc.finds || db.touches != tc.touches {
				t.Fatal("ordre ou nombre d'appels incorrect")
			}
			if tc.finds >= 1 && (db.ctx != ctx || !bytes.Equal(db.hash, sessionHash[:])) {
				t.Fatal("lecture avec mauvais contexte/hash")
			}
			if tc.touches == 1 && (db.touchCtx != ctx || !bytes.Equal(db.touchHash, sessionHash[:]) || db.touchNow != now || db.touchIdleCutoff != now.Add(-30*time.Minute) || db.touchCutoff != now.Add(-30*time.Second)) {
				t.Fatal("Touch avec mauvais contexte/hash/instant")
			}
			if db.creates != 0 || db.revokes != 0 || !reflect.DeepEqual(db.record, record) {
				t.Fatal("écriture ou mutation inattendue")
			}
		})
	}
}

// Ce double distingue les erreurs de lecture et de révocation et trace l'ordre.
// La vérification CSRF reste réelle : ses refus doivent arrêter la trace après Find.
type csrfRevocationRepo struct {
	*sessionRepoDouble
	events    *[]string
	revokeErr error
	findCtx   context.Context
	findHash  []byte
}

func (d *csrfRevocationRepo) FindByTokenHash(ctx context.Context, hash []byte) (SessionRecord, error) {
	*d.events = append(*d.events, "find")
	d.findCtx, d.findHash = ctx, bytes.Clone(hash)
	return d.sessionRepoDouble.FindByTokenHash(ctx, hash)
}

func (d *csrfRevocationRepo) RevokeByTokenHash(ctx context.Context, hash []byte, at time.Time) error {
	*d.events = append(*d.events, "revoke")
	d.sessionRepoDouble.RevokeByTokenHash(ctx, hash, at)
	return d.revokeErr
}

func TestServiceRevokeWithCSRF(t *testing.T) {
	// Toutes les valeurs sont fictives. Aucun serveur ou SQL réel n'est utilisé.
	raw := bytes.Repeat([]byte{0x41}, 32)
	sessionToken := base64.RawURLEncoding.EncodeToString(raw)
	sessionHash := sha256.Sum256(raw)
	csrfRaw := make([]byte, 32)
	csrfToken := base64.RawURLEncoding.EncodeToString(csrfRaw)
	csrfHash := sha256.Sum256(csrfRaw)
	other := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0xff}, 32))
	now := time.Date(2026, 9, 4, 12, 0, 0, 123, time.UTC)
	technical := &validationFailure{}
	for _, tc := range []struct {
		name                     string
		sessionToken, csrfToken  string
		change                   func(*SessionRecord)
		findErr, revokeErr, want error
		finds, revokes           int
	}{
		{name: "A_success", sessionToken: sessionToken, csrfToken: csrfToken, finds: 1, revokes: 1},
		// Absent et vide sont tous deux représentés par "" au niveau service.
		{name: "B_absent", sessionToken: sessionToken, want: ErrInvalidCSRFToken, finds: 1},
		{name: "C_empty", sessionToken: sessionToken, csrfToken: "", want: ErrInvalidCSRFToken, finds: 1},
		{name: "D_malformed", sessionToken: sessionToken, csrfToken: "!", want: ErrInvalidCSRFToken, finds: 1},
		{name: "E_wrong", sessionToken: sessionToken, csrfToken: other, want: ErrInvalidCSRFToken, finds: 1},
		{name: "F_other_session", sessionToken: sessionToken, csrfToken: other, want: ErrInvalidCSRFToken, finds: 1},
		{name: "noncanonical", sessionToken: sessionToken, csrfToken: csrfToken[:42] + "B", want: ErrInvalidCSRFToken, finds: 1},
		{name: "G_nil_hash", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.CSRFTokenHash = nil }, want: errInvalidCSRFHash, finds: 1},
		{name: "H_short_hash", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.CSRFTokenHash = make([]byte, 31) }, want: errInvalidCSRFHash, finds: 1},
		{name: "I_long_hash", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.CSRFTokenHash = make([]byte, 33) }, want: errInvalidCSRFHash, finds: 1},
		{name: "J_malformed_session", sessionToken: "!", want: ErrInvalidSessionToken},
		{name: "empty_session", want: ErrInvalidSessionToken},
		{name: "noncanonical_session", sessionToken: csrfToken[:42] + "B", want: ErrInvalidSessionToken},
		{name: "K_unknown", sessionToken: sessionToken, findErr: fmt.Errorf("lookup: %w", ErrSessionNotFound), want: ErrSessionNotFound, finds: 1},
		{name: "L_find_error", sessionToken: sessionToken, findErr: technical, want: technical, finds: 1},
		{name: "M_expired", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.ExpiresAt = now.Add(-time.Second) }, finds: 1, revokes: 1},
		{name: "N_idle", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.Session.LastSeenAt = now.Add(-31 * time.Minute) }, finds: 1, revokes: 1},
		{name: "O_inactive_user", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { r.UserActive = false }, finds: 1, revokes: 1},
		{name: "P_revoked", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { at := now.Add(-time.Minute); r.Session.RevokedAt = &at }, finds: 1, revokes: 1},
		{name: "Q_revoke_error", sessionToken: sessionToken, csrfToken: csrfToken, revokeErr: technical, want: technical, finds: 1, revokes: 1},
		{name: "X_no_identity_or_dates", sessionToken: sessionToken, csrfToken: csrfToken, change: func(r *SessionRecord) { *r = SessionRecord{Session: Session{CSRFTokenHash: csrfHash[:]}} }, finds: 1, revokes: 1},
		{name: "find_cancelled", sessionToken: sessionToken, findErr: context.Canceled, want: context.Canceled, finds: 1},
		{name: "revoke_deadline", sessionToken: sessionToken, csrfToken: csrfToken, revokeErr: context.DeadlineExceeded, want: context.DeadlineExceeded, finds: 1, revokes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := SessionRecord{Session: Session{UserID: 42, CSRFTokenHash: bytes.Clone(csrfHash[:]), CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour)}, Identity: Identity{UserID: 42}, UserActive: true}
			if tc.change != nil {
				tc.change(&record)
			}
			db := &sessionRepoDouble{record: record, err: tc.findErr}
			events := []string{}
			repo := &csrfRevocationRepo{sessionRepoDouble: db, events: &events, revokeErr: tc.revokeErr}
			clocks := 0
			svc := NewService(repo, func() time.Time { clocks++; events = append(events, "clock"); return now }, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err := svc.RevokeWithCSRF(ctx, tc.sessionToken, tc.csrfToken)
			if !errors.Is(err, tc.want) {
				t.Fatal("erreur ou priorité incorrecte")
			}
			if tc.want == ErrInvalidSessionToken || tc.want == ErrSessionNotFound || tc.want == ErrInvalidCSRFToken {
				if err != tc.want {
					t.Fatal("sentinelle attendue")
				}
			} else if tc.want != nil {
				if err == tc.want || errors.Is(err, ErrInvalidCSRFToken) || errors.Is(err, ErrInvalidSessionToken) || errors.Is(err, ErrSessionNotFound) {
					t.Fatal("erreur technique non enveloppée ou convertie")
				}
			}
			if tc.want == technical {
				var cause *validationFailure
				if !errors.As(err, &cause) || cause != technical {
					t.Fatal("cause typée perdue")
				}
			}
			if err != nil {
				for _, secret := range []string{sessionToken, csrfToken, other, string(sessionHash[:]), string(csrfHash[:]), fmt.Sprintf("%x", sessionHash), fmt.Sprintf("%x", csrfHash), technical.Error()} {
					if strings.Contains(err.Error(), secret) {
						t.Fatal("donnée sensible exposée")
					}
				}
			}
			wantEvents := []string{}
			if tc.finds == 1 {
				wantEvents = append(wantEvents, "find")
			}
			if tc.revokes == 1 {
				wantEvents = append(wantEvents, "clock", "revoke")
			}
			if !reflect.DeepEqual(events, wantEvents) || clocks != tc.revokes || db.finds != tc.finds || db.revokes != tc.revokes {
				t.Fatal("ordre ou nombre d'appels incorrect")
			}
			if tc.finds == 1 && (repo.findCtx != ctx || !bytes.Equal(repo.findHash, sessionHash[:])) {
				t.Fatal("lecture avec mauvais contexte/hash")
			}
			if tc.revokes == 1 && (db.ctx != ctx || !bytes.Equal(db.hash, sessionHash[:]) || db.revoked != now) {
				t.Fatal("révocation avec mauvais contexte/hash/instant")
			}
			if db.touches != 0 || db.creates != 0 || !reflect.DeepEqual(db.record, record) {
				t.Fatal("Touch, création ou mutation inattendue")
			}
		})
	}
}
