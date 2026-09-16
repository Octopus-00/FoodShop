package sessions_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/sessions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// execDouble capture SQL, contexte et arguments sans serveur PostgreSQL.
// CommandTag simule le résultat du pilote : INSERT 0 1, UPDATE 1 ou UPDATE 0.
type execDouble struct {
	ctx   context.Context
	sql   string
	args  []any
	calls int
	tag   pgconn.CommandTag
	err   error
	row   pgx.Row
}

func (d *execDouble) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.calls++
	return d.tag, d.err
}

var _ sessions.DBTX = (*pgx.Conn)(nil)
var _ sessions.DBTX = (*pgxpool.Pool)(nil)

// Le double enregistre aussi les lectures ; il n'ouvre aucune connexion.
func (d *execDouble) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.calls++
	return d.row
}

// Une fonction munie d'une méthode Scan satisfait la petite interface pgx.Row.
// Chaque test choisit les colonnes renvoyées ou l'erreur simulée.
type rowDouble func(dest ...any) error

func (r rowDouble) Scan(dest ...any) error { return r(dest...) }

func TestFindByTokenHash(t *testing.T) {
	created := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	revoked := created.Add(time.Minute)
	for _, tc := range []struct {
		name    string
		active  bool
		revoked *time.Time
	}{
		{"actif_non_revoquee", true, nil},
		{"actif_revoquee", true, &revoked},
		{"inactif_non_revoquee", false, nil},
		{"inactif_revoquee", false, &revoked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hash := bytes.Repeat([]byte{0x41}, 32)
			want := sessions.SessionRecord{
				Session: sessions.Session{
					TokenHash: hash, UserID: 42,
					CSRFTokenHash: bytes.Repeat([]byte{0x42}, 32),
					CreatedAt:     created, LastSeenAt: created.Add(time.Second),
					ExpiresAt: created.Add(time.Hour), RevokedAt: tc.revoked,
				},
				Identity:   sessions.Identity{UserID: 42, Email: "test@example.invalid", Role: "customer", CustomerType: "individual"},
				UserActive: tc.active,
			}
			// Les valeurs suivent le SELECT. Le pointeur typé nil représente SQL NULL.
			values := []any{want.Session.TokenHash, want.Session.UserID,
				want.Session.CSRFTokenHash, want.Session.CreatedAt, want.Session.LastSeenAt,
				want.Session.ExpiresAt, want.Session.RevokedAt, want.Identity.Email,
				want.Identity.Role, want.Identity.CustomerType, want.UserActive}
			db := &execDouble{row: rowDouble(func(dest ...any) error {
				if len(dest) != len(values) {
					t.Fatal("nombre de destinations Scan incorrect")
				}
				for i, value := range values {
					// Elem désigne la variable pointée ; Set simule l'affectation de pgx.
					target := reflect.ValueOf(dest[i]).Elem()
					if target.Type() != reflect.TypeOf(value) {
						t.Fatalf("type incorrect à la colonne %d", i)
					}
					target.Set(reflect.ValueOf(value))
				}
				return nil
			})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got, err := sessions.NewRepository(db).FindByTokenHash(ctx, hash)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("E-I: mapping session/identité/active incorrect")
			}
			if !reflect.DeepEqual(db.args, []any{hash}) || strings.Contains(db.sql, string(hash)) {
				t.Fatal("A: hash modifié ou concaténé au SQL")
			}
			// Normaliser les espaces autorise le formatage, mais pas d'autres colonnes
			// ou un filtre qui masquerait les comptes inactifs et sessions révoquées.
			wantSQL := "SELECT s.token_hash, s.user_id, s.csrf_token_hash, s.created_at, s.last_seen_at, s.expires_at, s.revoked_at, u.email, u.role, u.customer_type, u.active FROM sessions AS s JOIN users AS u ON u.id = s.user_id WHERE s.token_hash = $1;"
			if strings.Join(strings.Fields(db.sql), " ") != wantSQL {
				t.Fatal("B/C: SELECT ou jointure incorrect")
			}
			if strings.Contains(strings.ToLower(db.sql), "password_hash") || strings.Contains(db.sql, "*") {
				t.Fatal("D: colonne interdite sélectionnée")
			}
			if db.ctx != ctx || db.calls != 1 {
				t.Fatal("M: contexte ou nombre d'appels incorrect")
			}
		})
	}
}

func TestFindByTokenHashErrors(t *testing.T) {
	const sensitive = "SENTINEL_PRIVATE_DATABASE_DETAIL"
	technical := &pgconn.PgError{Code: "08006", Message: sensitive}
	for _, tc := range []struct {
		name  string
		cause error
		want  error
	}{
		{"absente", pgx.ErrNoRows, sessions.ErrSessionNotFound},
		{"absence_encapsulee", fmt.Errorf("scan: %w", pgx.ErrNoRows), sessions.ErrSessionNotFound},
		{"technique", technical, technical},
		{"annulation", context.Canceled, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &execDouble{row: rowDouble(func(dest ...any) error {
				// Une erreur après une affectation ne doit jamais livrer un résultat partiel.
				*dest[0].(*[]byte) = []byte{1, 2, 3}
				*dest[1].(*int64) = 42
				return tc.cause
			})}
			got, err := sessions.NewRepository(db).FindByTokenHash(context.Background(), []byte{1})
			if !reflect.DeepEqual(got, sessions.SessionRecord{}) {
				t.Fatal("L: résultat partiel retourné après une erreur")
			}
			if !errors.Is(err, tc.want) {
				t.Fatal("J/K: identité de l'erreur perdue")
			}
			if tc.want == sessions.ErrSessionNotFound && err != sessions.ErrSessionNotFound {
				t.Fatal("J: sentinelle attendue")
			}
			if tc.cause == technical {
				var pgErr *pgconn.PgError
				if err == technical || !errors.As(err, &pgErr) || pgErr != technical {
					t.Fatal("K: erreur technique non encapsulée ou type perdu")
				}
				if strings.Contains(err.Error(), sensitive) {
					t.Fatal("message sensible exposé")
				}
			}
		})
	}
}

func TestIdentityFields(t *testing.T) {
	// Cette structure doit rester dépourvue de secrets et de l'état UserActive.
	typ := reflect.TypeOf(sessions.Identity{})
	want := []string{"UserID", "Email", "Role", "CustomerType"}
	if typ.NumField() != len(want) {
		t.Fatal("champ inattendu dans Identity")
	}
	for i, name := range want {
		if typ.Field(i).Name != name {
			t.Fatal("champ inattendu dans Identity")
		}
	}
}

func TestCreate(t *testing.T) {
	created := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	revoked := created.Add(time.Minute)
	// Les sous-tests contrôlent explicitement NULL et une date de révocation fournie.
	for _, tc := range []struct {
		name    string
		revoked *time.Time
	}{
		{"non_revoquee", nil}, {"revoquee", &revoked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := sessions.Session{
				TokenHash: bytes.Repeat([]byte{0x41}, 32), UserID: 42,
				CSRFTokenHash: bytes.Repeat([]byte{0x42}, 32), CreatedAt: created,
				LastSeenAt: created.Add(time.Second), ExpiresAt: created.Add(time.Hour), RevokedAt: tc.revoked,
			}
			db := &execDouble{tag: pgconn.NewCommandTag("INSERT 0 1")}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if err := sessions.NewRepository(db).Create(ctx, session); err != nil {
				t.Fatal("insertion simulée refusée")
			}
			wantSQL := "INSERT INTO sessions ( token_hash, user_id, csrf_token_hash, created_at, last_seen_at, expires_at, revoked_at ) VALUES ($1, $2, $3, $4, $5, $6, $7);"
			if strings.Join(strings.Fields(db.sql), " ") != wantSQL {
				t.Fatal("A: INSERT incorrect")
			}
			wantArgs := []any{session.TokenHash, session.UserID, session.CSRFTokenHash, session.CreatedAt, session.LastSeenAt, session.ExpiresAt, session.RevokedAt}
			if !reflect.DeepEqual(db.args, wantArgs) {
				t.Fatal("B/E: arguments ou dates modifiés")
			}
			if db.ctx != ctx || db.calls != 1 {
				t.Fatal("D: contexte ou nombre d'appels incorrect")
			}
			for _, hash := range [][]byte{session.TokenHash, session.CSRFTokenHash} {
				if strings.Contains(db.sql, string(hash)) {
					t.Fatal("C: hash concaténé au SQL")
				}
			}
		})
	}
}

func TestRevoke(t *testing.T) {
	// Zéro ligne signifie session absente OU déjà révoquée : pas d'erreur métier.
	for _, tag := range []string{"UPDATE 1", "UPDATE 0"} {
		t.Run(tag, func(t *testing.T) {
			db := &execDouble{tag: pgconn.NewCommandTag(tag)}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			hash := bytes.Repeat([]byte{0x43}, 32)
			when := time.Date(2026, 9, 3, 13, 0, 0, 0, time.UTC)
			if err := sessions.NewRepository(db).RevokeByTokenHash(ctx, hash, when); err != nil {
				t.Fatal("révocation idempotente refusée")
			}
			wantSQL := "UPDATE sessions SET revoked_at = $2 WHERE token_hash = $1 AND revoked_at IS NULL;"
			if strings.Join(strings.Fields(db.sql), " ") != wantSQL {
				t.Fatal("G: UPDATE incorrect")
			}
			if !reflect.DeepEqual(db.args, []any{hash, when}) || strings.Contains(db.sql, string(hash)) {
				t.Fatal("H/I: arguments incorrects")
			}
			if db.ctx != ctx || db.calls != 1 {
				t.Fatal("contexte non transmis")
			}
		})
	}
}

func TestSQLErrors(t *testing.T) {
	// F/J/K : une violation de CHECK doit garder son identité et son type,
	// sans recopier le message sensible du pilote dans le message du repository.
	const sensitive = "SENTINEL_TOKEN_HASH_CSRF"
	cause := &pgconn.PgError{Code: "23514", Message: sensitive, Detail: sensitive}
	for _, op := range []string{"create", "revoke"} {
		t.Run(op, func(t *testing.T) {
			db := &execDouble{err: cause}
			repo := sessions.NewRepository(db)
			var err error
			if op == "create" {
				err = repo.Create(context.Background(), sessions.Session{})
			} else {
				err = repo.RevokeByTokenHash(context.Background(), []byte(sensitive), time.Time{})
			}
			var pgErr *pgconn.PgError
			if err == cause || !errors.Is(err, cause) || !errors.As(err, &pgErr) || pgErr != cause {
				t.Fatal("cause SQL perdue")
			}
			if strings.Contains(err.Error(), sensitive) {
				t.Fatal("K: données sensibles exposées")
			}
		})
	}
}

func TestSessionFields(t *testing.T) {
	// M : vérifier la liste des champs évite l'ajout involontaire d'un token original.
	typ := reflect.TypeOf(sessions.Session{})
	names := []string{"TokenHash", "UserID", "CSRFTokenHash", "CreatedAt", "LastSeenAt", "ExpiresAt", "RevokedAt"}
	if typ.NumField() != len(names) {
		t.Fatal("champ inattendu")
	}
	for i, name := range names {
		if typ.Field(i).Name != name {
			t.Fatal("champ inattendu")
		}
	}
}

// L est aussi contrôlé à la lecture du repository : aucun import crypto, aucune
// génération de token/hash ou appel à time.Now. Les assertions d'arguments ci-dessus
// vérifient que les valeurs préparées sont transmises telles quelles.

func TestTouchIfValid(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	idleCutoff := now.Add(-30 * time.Minute)
	touchCutoff := now.Add(-30 * time.Second)
	hash := bytes.Repeat([]byte{0x41}, 32)
	for _, tc := range []struct {
		tag         string
		ok, failure bool
	}{
		{"UPDATE 1", true, false}, {"UPDATE 0", false, false}, {"UPDATE 2", false, true},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			db := &execDouble{tag: pgconn.NewCommandTag(tc.tag)}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ok, err := sessions.NewRepository(db).TouchIfValid(ctx, hash, now, idleCutoff, touchCutoff)
			if ok != tc.ok || (err != nil) != tc.failure {
				t.Fatal("RowsAffected mal interprété")
			}
			// La normalisation tolère le formatage ; les opérateurs stricts et GREATEST
			// doivent rester exacts. Aucun RETURNING ni changement de expires_at.
			wantSQL := "UPDATE sessions AS s SET last_seen_at = GREATEST(s.last_seen_at, $2) WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND $2 >= s.created_at AND $2 < s.expires_at AND s.last_seen_at > $3 AND s.last_seen_at <= $4 AND EXISTS ( SELECT 1 FROM users AS u WHERE u.id = s.user_id AND u.active = TRUE );"
			if strings.Join(strings.Fields(db.sql), " ") != wantSQL {
				t.Fatal("conditions UPDATE incorrectes")
			}
			if !reflect.DeepEqual(db.args, []any{hash, now, idleCutoff, touchCutoff}) || strings.Contains(db.sql, string(hash)) {
				t.Fatal("paramètres incorrects")
			}
			if db.ctx != ctx || db.calls != 1 {
				t.Fatal("contexte ou nombre d'appels incorrect")
			}
		})
	}
}

func TestTouchIfValidErrors(t *testing.T) {
	cause := &pgconn.PgError{Code: "08006", Message: "SENTINEL_PRIVATE_DETAIL"}
	db := &execDouble{tag: pgconn.NewCommandTag("UPDATE 1"), err: cause}
	ok, err := sessions.NewRepository(db).TouchIfValid(context.Background(), []byte{1}, time.Time{}, time.Time{}, time.Time{})
	var pgErr *pgconn.PgError
	if ok || err == cause || !errors.Is(err, cause) || !errors.As(err, &pgErr) || pgErr != cause {
		t.Fatal("erreur SQL perdue")
	}
	if strings.Contains(err.Error(), cause.Message) {
		t.Fatal("message du pilote exposé")
	}
}
