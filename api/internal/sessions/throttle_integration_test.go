package sessions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type sessionReadBarrier struct {
	target int64
	count  atomic.Int64
	ready  chan struct{}
}

func (b *sessionReadBarrier) wait() {
	current := b.count.Add(1)
	if current == b.target {
		close(b.ready)
	}
	if current <= b.target {
		<-b.ready
	}
}

type barrierSessionRepository struct {
	inner   *Repository
	barrier *sessionReadBarrier
}

func (r *barrierSessionRepository) FindByTokenHash(ctx context.Context, hash []byte) (SessionRecord, error) {
	record, err := r.inner.FindByTokenHash(ctx, hash)
	if err == nil {
		r.barrier.wait()
	}
	return record, err
}

func (r *barrierSessionRepository) Create(ctx context.Context, session Session) error {
	return r.inner.Create(ctx, session)
}

func (r *barrierSessionRepository) RevokeByTokenHash(ctx context.Context, hash []byte, at time.Time) error {
	return r.inner.RevokeByTokenHash(ctx, hash, at)
}

func (r *barrierSessionRepository) TouchIfValid(ctx context.Context, hash []byte, now, idleCutoff, touchCutoff time.Time) (bool, error) {
	return r.inner.TouchIfValid(ctx, hash, now, idleCutoff, touchCutoff)
}

func TestSessionTouchThrottleWithTwoPostgreSQLPools(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run isolated PostgreSQL integration tests")
	}
	ctx := context.Background()
	adminConfig, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	adminConfig.ConnConfig.Host = envOr("DB_HOST", "127.0.0.1")
	adminConfig.ConnConfig.Port = uint16(envInt(t, "DB_PORT", 5432))
	adminConfig.ConnConfig.User = os.Getenv("DB_USER")
	adminConfig.ConnConfig.Password = os.Getenv("DB_PASSWORD")
	adminConfig.ConnConfig.Database = envOr("DB_ADMIN_DB", "postgres")
	admin, err := pgxpool.NewWithConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	database := fmt.Sprintf("foodshop_sessions_throttle_%d_%d", os.Getpid(), time.Now().UnixNano())
	identifier := pgx.Identifier{database}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatalf("create isolated database: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname=$1", database)
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier)
	}()

	newPool := func() *pgxpool.Pool {
		config := adminConfig.Copy()
		config.ConnConfig.Database = database
		config.MaxConns = 4
		pool, poolErr := pgxpool.NewWithConfig(ctx, config)
		if poolErr != nil {
			t.Fatal(poolErr)
		}
		return pool
	}
	poolA, poolB := newPool(), newPool()
	defer poolA.Close()
	defer poolB.Close()

	_, err = poolA.Exec(ctx, `
CREATE TABLE users (
    id BIGINT PRIMARY KEY,
    email TEXT NOT NULL,
    role TEXT NOT NULL,
    customer_type TEXT NOT NULL,
    active BOOLEAN NOT NULL
);
CREATE TABLE sessions (
    token_hash BYTEA PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    csrf_token_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL
);
CREATE TABLE session_touch_audit (id BIGSERIAL PRIMARY KEY);
CREATE FUNCTION audit_session_touch() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO session_touch_audit DEFAULT VALUES;
    RETURN NEW;
END;
$$;
CREATE TRIGGER sessions_touch_audit
AFTER UPDATE OF last_seen_at ON sessions
FOR EACH ROW WHEN (OLD.last_seen_at IS DISTINCT FROM NEW.last_seen_at)
EXECUTE FUNCTION audit_session_touch();`)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	raw := bytes.Repeat([]byte{0x51}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256(raw)
	csrf := sha256.Sum256(bytes.Repeat([]byte{0x52}, 32))
	if _, err = poolA.Exec(ctx, `INSERT INTO users(id,email,role,customer_type,active) VALUES(1,'perf-session@foodshop.perf.invalid','USER','INDIVIDUAL',TRUE)`); err != nil {
		t.Fatal(err)
	}
	if _, err = poolA.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,csrf_token_hash,created_at,last_seen_at,expires_at)
VALUES($1,1,$2,$3,$4,$5)`, hash[:], csrf[:], now.Add(-time.Hour), now.Add(-31*time.Second), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	const validations = 32
	barrier := &sessionReadBarrier{target: validations, ready: make(chan struct{})}
	services := []*Service{
		NewService(&barrierSessionRepository{inner: NewRepository(poolA), barrier: barrier}, func() time.Time { return now }, nil),
		NewService(&barrierSessionRepository{inner: NewRepository(poolB), barrier: barrier}, func() time.Time { return now }, nil),
	}
	errorsSeen := make(chan error, validations)
	var group sync.WaitGroup
	for index := range validations {
		group.Add(1)
		go func(service *Service) {
			defer group.Done()
			identity, validateErr := service.Validate(ctx, token)
			if validateErr == nil && identity.UserID != 1 {
				validateErr = fmt.Errorf("unexpected identity")
			}
			errorsSeen <- validateErr
		}(services[index%len(services)])
	}
	group.Wait()
	close(errorsSeen)
	for validateErr := range errorsSeen {
		if validateErr != nil {
			t.Fatalf("concurrent validation failed: %v", validateErr)
		}
	}
	assertTouchState(t, poolA, now, 1)

	// Les validations suivantes utilisent deux pools mais restent dans la fenêtre.
	recentServices := []*Service{
		NewService(NewRepository(poolA), func() time.Time { return now.Add(29*time.Second + 999*time.Millisecond) }, nil),
		NewService(NewRepository(poolB), func() time.Time { return now.Add(29*time.Second + 999*time.Millisecond) }, nil),
	}
	for index := range 20 {
		if _, err := recentServices[index%2].Validate(ctx, token); err != nil {
			t.Fatal(err)
		}
	}
	assertTouchState(t, poolA, now, 1)

	// Exactement au seuil, une nouvelle fenêtre autorise exactement une écriture.
	boundaryNow := now.Add(30 * time.Second)
	if _, err := NewService(NewRepository(poolB), func() time.Time { return boundaryNow }, nil).Validate(ctx, token); err != nil {
		t.Fatal(err)
	}
	assertTouchState(t, poolA, boundaryNow, 2)
}

func assertTouchState(t *testing.T, pool *pgxpool.Pool, wantLastSeen time.Time, wantUpdates int) {
	t.Helper()
	var lastSeen time.Time
	var updates int
	if err := pool.QueryRow(context.Background(), `SELECT last_seen_at,(SELECT count(*) FROM session_touch_audit) FROM sessions`).Scan(&lastSeen, &updates); err != nil {
		t.Fatal(err)
	}
	if !lastSeen.Equal(wantLastSeen) || updates != wantUpdates {
		t.Fatalf("touch state: last_seen=%s updates=%d, want %s/%d", lastSeen, updates, wantLastSeen, wantUpdates)
	}
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func envInt(t *testing.T, name string, fallback int) int {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	var parsed int
	if _, err := fmt.Sscan(value, &parsed); err != nil || parsed < 1 || parsed > 65535 {
		t.Fatalf("invalid %s", name)
	}
	return parsed
}
