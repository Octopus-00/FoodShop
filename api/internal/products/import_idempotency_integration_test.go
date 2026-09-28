package products

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
)

// Le test s'appuie sur l'unicité PostgreSQL plutôt que sur un pré-check : une course de même clé
// doit se résoudre en replay ou conflit selon le hash persistant.
func TestProductImportIdempotencyRepositoryPostgreSQL(t *testing.T) {
	database := testdb.Create(t, "prodimportidem", "../../migrations")
	pool := database.Pool
	ctx := context.Background()
	adminA := insertProductImportAdmin(t, ctx, pool, "a")
	adminB := insertProductImportAdmin(t, ctx, pool, "b")
	hash := sha256.Sum256([]byte(`{"schema_version":2}`))
	result := json.RawMessage(`{"summary":{"created":1},"operations":[{"product_index":0,"id":"42","reference":"P000042"}]}`)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = lockProductImportExecution(ctx, tx, adminA, "shared-key"); err != nil {
		t.Fatal(err)
	}
	lookup, err := getProductImportExecution(ctx, tx, adminA, "shared-key", hash)
	if err != nil || lookup.Decision != productImportExecutionAbsent {
		t.Fatalf("initial lookup=%+v err=%v", lookup, err)
	}
	inserted, err := insertProductImportExecution(ctx, tx, productImportExecution{
		AdminUserID: adminA, IdempotencyKey: "shared-key", RequestSHA256: hash,
		SchemaVersion: 2, ResultJSON: result,
	})
	if err != nil || inserted.ID <= 0 || inserted.CreatedAt.IsZero() {
		t.Fatalf("insert=%+v err=%v", inserted, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = lockProductImportExecution(ctx, tx, adminA, "shared-key"); err != nil {
		t.Fatal(err)
	}
	lookup, err = getProductImportExecution(ctx, tx, adminA, "shared-key", hash)
	if err != nil || lookup.Decision != productImportExecutionReplay || !sameJSON(result, lookup.Execution.ResultJSON) {
		t.Fatalf("replay=%+v err=%v", lookup, err)
	}
	conflict, err := getProductImportExecution(ctx, tx, adminA, "shared-key", sha256.Sum256([]byte("different")))
	if err != nil || conflict.Decision != productImportExecutionConflict {
		t.Fatalf("conflict=%+v err=%v", conflict, err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	assertProductImportExecutionRollback(t, ctx, pool, adminA)
	assertProductImportExecutionUnique(t, ctx, pool, adminA, hash, result)
	assertProductImportExecutionLockScopes(t, ctx, pool, adminA, adminB)
}

func sameJSON(left, right json.RawMessage) bool {
	var leftValue any
	var rightValue any
	return json.Unmarshal(left, &leftValue) == nil &&
		json.Unmarshal(right, &rightValue) == nil &&
		reflect.DeepEqual(leftValue, rightValue)
}

func assertProductImportExecutionRollback(t *testing.T, ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}, adminID int64) {
	t.Helper()
	hash := sha256.Sum256([]byte("rollback"))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = insertProductImportExecution(ctx, tx, productImportExecution{
		AdminUserID: adminID, IdempotencyKey: "rollback-key", RequestSHA256: hash,
		SchemaVersion: 2, ResultJSON: json.RawMessage(`{"ok":true}`),
	}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM product_import_executions WHERE admin_user_id=$1 AND idempotency_key='rollback-key'`, adminID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rolled back execution persisted: count=%d err=%v", count, err)
	}
}

func assertProductImportExecutionUnique(t *testing.T, ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, adminID int64, hash [sha256.Size]byte, result json.RawMessage) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = insertProductImportExecution(ctx, tx, productImportExecution{
		AdminUserID: adminID, IdempotencyKey: "shared-key", RequestSHA256: hash,
		SchemaVersion: 2, ResultJSON: result,
	})
	if !errors.Is(err, errProductImportExecutionExists) {
		t.Fatalf("duplicate execution err=%v", err)
	}
}

func assertProductImportExecutionLockScopes(t *testing.T, ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, adminA, adminB int64) {
	t.Helper()
	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(ctx)
	if err = lockProductImportExecution(ctx, holder, adminA, "lock-key"); err != nil {
		t.Fatal(err)
	}

	assertLockIndependent := func(adminID int64, key string) {
		t.Helper()
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatal(beginErr)
		}
		defer tx.Rollback(ctx)
		lockCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if lockErr := lockProductImportExecution(lockCtx, tx, adminID, key); lockErr != nil {
			t.Fatalf("independent Admin/key blocked: admin=%d key=%s err=%v", adminID, key, lockErr)
		}
	}
	assertLockIndependent(adminB, "lock-key")
	assertLockIndependent(adminA, "other-key")

	type lockResult struct {
		tx  pgx.Tx
		err error
	}
	started := make(chan struct{})
	result := make(chan lockResult, 1)
	go func() {
		blocked, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			close(started)
			result <- lockResult{err: beginErr}
			return
		}
		close(started)
		result <- lockResult{tx: blocked, err: lockProductImportExecution(ctx, blocked, adminA, "lock-key")}
	}()
	<-started
	select {
	case concurrent := <-result:
		if concurrent.tx != nil {
			_ = concurrent.tx.Rollback(ctx)
		}
		t.Fatalf("same Admin/key did not block: %v", concurrent.err)
	case <-time.After(200 * time.Millisecond):
	}
	if err = holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case concurrent := <-result:
		if concurrent.err != nil {
			t.Fatalf("same Admin/key failed after release: %v", concurrent.err)
		}
		if err = concurrent.tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("same Admin/key stayed blocked after transaction release")
	}

	after, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Rollback(ctx)
	if err = lockProductImportExecution(ctx, after, adminA, "lock-key"); err != nil {
		t.Fatalf("same Admin/key stayed locked after transaction: %v", err)
	}
}

func insertProductImportAdmin(t *testing.T, ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, suffix string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(ctx, `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role,active)
        VALUES($1,'hash','Import','Admin','INDIVIDUAL','ADMIN',TRUE)
        RETURNING id`, "product-import-"+suffix+"@example.invalid").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
