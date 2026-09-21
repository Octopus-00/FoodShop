package products

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestProductImportExecutionIdentityAndAdvisoryScope(t *testing.T) {
	for _, test := range []struct {
		admin int64
		key   string
		valid bool
	}{
		{1, "import-key", true},
		{1, strings.Repeat("x", 128), true},
		{0, "import-key", false},
		{1, "", false},
		{1, " key", false},
		{1, "key ", false},
		{1, "two words", false},
		{1, "clé", false},
		{1, strings.Repeat("x", 129), false},
	} {
		err := validateProductImportExecutionIdentity(test.admin, test.key)
		if (err == nil) != test.valid {
			t.Fatalf("admin=%d key=%q valid=%t err=%v", test.admin, test.key, test.valid, err)
		}
	}

	base := productImportExecutionAdvisoryKey(1, "same")
	if base == productImportExecutionAdvisoryKey(2, "same") || base == productImportExecutionAdvisoryKey(1, "other") {
		t.Fatal("sample Admin/key lock scopes collided")
	}
}

func TestProductImportExecutionPrimitivesUseCallerOwnedDBTX(t *testing.T) {
	ctx := context.Background()
	db := &callerOwnedProductDBTX{}
	if err := lockProductImportExecution(ctx, db, 7, "key-7"); err != nil {
		t.Fatal(err)
	}
	if len(db.executes) != 1 || !strings.Contains(db.executes[0], "pg_advisory_xact_lock") || len(db.execArgs[0]) != 1 {
		t.Fatalf("unexpected advisory lock call: SQL=%#v args=%#v", db.executes, db.execArgs)
	}

	hash := sha256.Sum256([]byte("document"))
	db.rows = []pgx.Row{updateErrorRow(pgx.ErrNoRows)}
	lookup, err := getProductImportExecution(ctx, db, 7, "key-7", hash)
	if err != nil || lookup.Decision != productImportExecutionAbsent {
		t.Fatalf("absent lookup=%+v err=%v", lookup, err)
	}

	createdAt := time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC)
	db.rows = []pgx.Row{productImportExecutionRow(12, createdAt)}
	inserted, err := insertProductImportExecution(ctx, db, productImportExecution{
		AdminUserID: 7, IdempotencyKey: "key-7", RequestSHA256: hash,
		SchemaVersion: 2, ResultJSON: json.RawMessage(`{"operations":[{"product_index":0,"id":"42","reference":"P000042"}]}`),
	})
	if err != nil || inserted.ID != 12 || !inserted.CreatedAt.Equal(createdAt) {
		t.Fatalf("inserted=%+v err=%v", inserted, err)
	}
	if len(db.queries) != 2 || !strings.Contains(db.queries[1], "INSERT INTO product_import_executions") {
		t.Fatalf("unexpected queries: %#v", db.queries)
	}
}

func TestProductImportExecutionLookupUsesFullSHA256(t *testing.T) {
	ctx := context.Background()
	stored := sha256.Sum256([]byte("stored"))
	createdAt := time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC)
	row := func() pgx.Row {
		return updateRow(func(dest ...any) error {
			values := []any{int64(9), int64(7), "key", stored[:], 2, json.RawMessage(`{"summary":{"created":1}}`), createdAt}
			for index, value := range values {
				reflect.ValueOf(dest[index]).Elem().Set(reflect.ValueOf(value))
			}
			return nil
		})
	}
	for _, test := range []struct {
		name     string
		hash     [sha256.Size]byte
		decision productImportExecutionDecision
	}{
		{"replay", stored, productImportExecutionReplay},
		{"conflict", sha256.Sum256([]byte("different")), productImportExecutionConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &callerOwnedProductDBTX{rows: []pgx.Row{row()}}
			lookup, err := getProductImportExecution(ctx, db, 7, "key", test.hash)
			if err != nil || lookup.Decision != test.decision || lookup.Execution.RequestSHA256 != stored {
				t.Fatalf("lookup=%+v err=%v", lookup, err)
			}
		})
	}
}

func TestProductImportExecutionRejectsNonObjectResult(t *testing.T) {
	db := &callerOwnedProductDBTX{}
	for _, result := range []json.RawMessage{nil, json.RawMessage(`null`), json.RawMessage(`[]`), json.RawMessage(`invalid`)} {
		_, err := insertProductImportExecution(context.Background(), db, productImportExecution{
			AdminUserID: 1, IdempotencyKey: "key", SchemaVersion: 2, ResultJSON: result,
		})
		if !errors.Is(err, errInvalidProductImportExecution) {
			t.Fatalf("result=%s err=%v", result, err)
		}
	}
}

func productImportExecutionRow(id int64, createdAt time.Time) pgx.Row {
	return updateRow(func(dest ...any) error {
		reflect.ValueOf(dest[0]).Elem().SetInt(id)
		reflect.ValueOf(dest[1]).Elem().Set(reflect.ValueOf(createdAt))
		return nil
	})
}
