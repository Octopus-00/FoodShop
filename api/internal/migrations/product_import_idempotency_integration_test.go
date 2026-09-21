package migrations_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestProductImportIdempotencyMigrationPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	ctx := context.Background()
	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 76))
	if err := runner.Run(); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}
	var applied int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version='076_add_product_import_idempotency'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration count=%d err=%v", applied, err)
	}

	adminA := migrationProductImportAdmin(t, ctx, conn, "a")
	adminB := migrationProductImportAdmin(t, ctx, conn, "b")
	validHash := make([]byte, 32)
	var id int64
	if err := conn.QueryRow(ctx, `INSERT INTO product_import_executions
        (admin_user_id,idempotency_key,request_sha256,schema_version,result_json)
        VALUES($1,'key-1',$2,2,'{"operations":[{"product_index":0,"id":"42","reference":"P000042"}]}'::jsonb)
        RETURNING id`, adminA, validHash).Scan(&id); err != nil || id <= 0 {
		t.Fatalf("valid execution id=%d err=%v", id, err)
	}
	var result string
	if err := conn.QueryRow(ctx, `SELECT result_json::text FROM product_import_executions WHERE id=$1`, id).Scan(&result); err != nil || !strings.Contains(result, `"product_index": 0`) {
		t.Fatalf("JSONB round trip=%q err=%v", result, err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO product_import_executions
        (admin_user_id,idempotency_key,request_sha256,schema_version,result_json)
        VALUES($1,'key-1',$2,2,'{}')`, adminB, validHash); err != nil {
		t.Fatalf("same key for another Admin rejected: %v", err)
	}

	assertMigrationProductImportRejected(t, conn, "duplicate Admin/key", "23505", "uq_product_import_execution_admin_key",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'key-1',$2,2,'{}')`, adminA, validHash)
	assertMigrationProductImportRejected(t, conn, "short hash", "23514", "chk_product_import_execution_hash",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'short-hash',$2,2,'{}')`, adminA, make([]byte, 31))
	assertMigrationProductImportRejected(t, conn, "empty key", "23514", "chk_product_import_execution_key",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'',$2,2,'{}')`, adminA, validHash)
	assertMigrationProductImportRejected(t, conn, "space key", "23514", "chk_product_import_execution_key",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'two words',$2,2,'{}')`, adminA, validHash)
	assertMigrationProductImportRejected(t, conn, "unicode key", "23514", "chk_product_import_execution_key",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'clé',$2,2,'{}')`, adminA, validHash)
	assertMigrationProductImportRejected(t, conn, "schema version zero", "23514", "chk_product_import_execution_schema_version",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'schema-zero',$2,0,'{}')`, adminA, validHash)
	assertMigrationProductImportRejected(t, conn, "non-object result", "23514", "chk_product_import_execution_result",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'array-result',$2,2,'[]')`, adminA, validHash)
	assertMigrationProductImportRejected(t, conn, "unknown Admin", "23503", "fk_product_import_execution_admin",
		`INSERT INTO product_import_executions(admin_user_id,idempotency_key,request_sha256,schema_version,result_json) VALUES($1,'unknown-admin',$2,2,'{}')`, adminB+999999, validHash)

	if _, err := conn.Exec(ctx, `DELETE FROM users WHERE id=$1`, adminA); err == nil {
		t.Fatal("Admin deletion ignored RESTRICT policy")
	}
}

func migrationProductImportAdmin(t *testing.T, ctx context.Context, conn interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, suffix string) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(ctx, `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role,active)
        VALUES($1,'hash','Migration','Admin','INDIVIDUAL','ADMIN',TRUE)
        RETURNING id`, "migration-product-import-"+suffix+"@example.invalid").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func assertMigrationProductImportRejected(t *testing.T, conn interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, name, code, constraint, statement string, arguments ...any) {
	t.Helper()
	_, err := conn.Exec(context.Background(), statement, arguments...)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Fatalf("%s: expected %s/%s, got %v", name, code, constraint, err)
	}
}
