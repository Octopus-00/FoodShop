package migrations_test

import (
	"context"
	"errors"
	"testing"

	"foodshop/api/internal/migrations"
	"foodshop/api/internal/testdb"
)

func TestVerifierIsReadOnlyAndDetectsVersionDifferences(t *testing.T) {
	database := testdb.Create(t, "schemaver", "../../migrations")
	ctx := context.Background()
	verifier := migrations.NewVerifier(database.Pool, "../../migrations")
	var before int
	if err := database.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := verifier.Verify(ctx); err != nil {
		t.Fatal("exact migration inventory rejected", err)
	}
	var after int
	if err := database.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&after); err != nil || after != before {
		t.Fatalf("verification mutated registry before=%d after=%d err=%v", before, after, err)
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version='011_1_fix_stock_movements_product_history';`); err != nil {
		t.Fatal(err)
	}
	if err := migrations.NewVerifier(tx, "../../migrations").Verify(ctx); !errors.Is(err, migrations.ErrSchemaNotCurrent) {
		t.Fatalf("missing version error=%v", err)
	}
	_ = tx.Rollback(ctx)

	tx, err = database.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES('999_unexpected');`); err != nil {
		t.Fatal(err)
	}
	if err := migrations.NewVerifier(tx, "../../migrations").Verify(ctx); !errors.Is(err, migrations.ErrSchemaNotCurrent) {
		t.Fatalf("unexpected version error=%v", err)
	}
	_ = tx.Rollback(ctx)
}

func TestVerifierRejectsAbsentRegistryWithoutCreatingIt(t *testing.T) {
	database := testdb.Create(t, "schemaabs", "")
	ctx := context.Background()
	err := migrations.NewVerifier(database.Pool, "../../migrations").Verify(ctx)
	if !errors.Is(err, migrations.ErrSchemaNotCurrent) {
		t.Fatalf("error=%v", err)
	}
	var exists bool
	if err := database.Pool.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("registry exists=%t err=%v", exists, err)
	}
}
