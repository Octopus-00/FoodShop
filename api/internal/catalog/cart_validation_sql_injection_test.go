package catalog

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/orders"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type cartSQLRows struct{}

func (cartSQLRows) Close()                                       {}
func (cartSQLRows) Err() error                                   { return nil }
func (cartSQLRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (cartSQLRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (cartSQLRows) Next() bool                                   { return false }
func (cartSQLRows) Scan(...any) error                            { return nil }
func (cartSQLRows) Values() ([]any, error)                       { return nil, nil }
func (cartSQLRows) RawValues() [][]byte                          { return nil }
func (cartSQLRows) Conn() *pgx.Conn                              { return nil }

type cartSQLDB struct {
	query string
	args  []any
	calls int
}

func (*cartSQLDB) QueryRow(context.Context, string, ...any) pgx.Row { panic("unexpected QueryRow") }
func (db *cartSQLDB) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	db.calls++
	db.query = query
	db.args = append([]any(nil), args...)
	return cartSQLRows{}, nil
}

func TestCartBulkPlaceholdersComeOnlyFromInternalIndices(t *testing.T) {
	one, _ := orders.ParseQuantity("1")
	maximum, err := orders.ParseQuantity("999999999.999")
	if err != nil {
		t.Fatal(err)
	}
	db := &cartSQLDB{}
	items := []CartValidationItem{{ProductID: 1, Quantity: one}, {ProductID: 9223372036854775807, Quantity: maximum}}
	products, err := NewRepository(db).FindCartProducts(context.Background(), catalogaudience.Individual, items)
	if err != nil || len(products) != 0 || db.calls != 1 {
		t.Fatalf("products=%v calls=%d err=%v", products, db.calls, err)
	}
	wantPrefix := "WITH requested(product_id,quantity,ordinal) AS (VALUES ($2::bigint,$3::numeric,0),($4::bigint,$5::numeric,1)) "
	if !strings.HasPrefix(db.query, wantPrefix) || strings.Count(db.query, "VALUES") != 1 {
		t.Fatalf("unexpected bulk SQL: %s", db.query)
	}
	wantArgs := []any{catalogaudience.Individual, int64(1), "1.000", int64(9223372036854775807), "999999999.999"}
	if !reflect.DeepEqual(db.args, wantArgs) {
		t.Fatalf("args=%#v want=%#v", db.args, wantArgs)
	}
}
