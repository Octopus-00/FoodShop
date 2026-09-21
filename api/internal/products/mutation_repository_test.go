package products

import (
	"context"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// callerOwnedProductDBTX ne possède volontairement aucune méthode Begin,
// Commit ou Rollback. Il caractérise la composabilité des primitives internes.
type callerOwnedProductDBTX struct {
	rows     []pgx.Row
	queries  []string
	executes []string
	execArgs [][]any
}

func (db *callerOwnedProductDBTX) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	db.executes = append(db.executes, sql)
	db.execArgs = append(db.execArgs, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (*callerOwnedProductDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("Query inattendu")
}

func (db *callerOwnedProductDBTX) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	db.queries = append(db.queries, sql)
	row := db.rows[0]
	db.rows = db.rows[1:]
	return row
}

func TestUpdateAdminForAudienceUsesCallerOwnedTransactionBoundary(t *testing.T) {
	current := time.Date(2026, 9, 21, 10, 0, 0, 0, time.UTC)
	changed := current.Add(time.Microsecond)
	result := productUpdatedTo(900)
	result.UpdatedAt = changed
	db := &callerOwnedProductDBTX{rows: []pgx.Row{
		scalarUpdateRow(current), scalarUpdateRow(int64(17)), scalarUpdateRow(changed), adminProductUpdateRow(result),
	}}

	got, err := updateAdminForAudience(context.Background(), db, catalogaudience.Company, 1,
		AdminUpdateParams{UpdateParams: updateParamsForPrice(900), ExpectedUpdatedAt: current})
	if err != nil || got.PriceCents != 900 || !got.UpdatedAt.Equal(changed) {
		t.Fatalf("primitive transactionnelle incorrecte: got=%+v err=%v", got, err)
	}
	if len(db.queries) != 4 || len(db.executes) != 1 {
		t.Fatalf("requêtes inattendues: query=%d exec=%d", len(db.queries), len(db.executes))
	}
	if !strings.Contains(db.queries[0], "products WHERE id=$1 FOR UPDATE") ||
		!strings.Contains(db.queries[1], "catalog_product_publications") ||
		!strings.Contains(db.queries[1], "FOR UPDATE") {
		t.Fatalf("ordre des verrous altéré: %#v", db.queries[:2])
	}
	if len(db.execArgs[0]) != 5 || db.execArgs[0][0] != int64(17) || db.execArgs[0][4] != changed {
		t.Fatalf("version Publication non synchronisée: %#v", db.execArgs[0])
	}
}
