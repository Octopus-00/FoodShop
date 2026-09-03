package sessions_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/sessions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
}

func (d *execDouble) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.ctx, d.sql, d.args = ctx, sql, args
	d.calls++
	return d.tag, d.err
}

var _ sessions.DBTX = (*pgx.Conn)(nil)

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
