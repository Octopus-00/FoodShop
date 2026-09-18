package stock

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type stockSQLRow func(...any) error

func (row stockSQLRow) Scan(dest ...any) error { return row(dest...) }

type stockSQLRows struct{}

func (stockSQLRows) Close()                                       {}
func (stockSQLRows) Err() error                                   { return nil }
func (stockSQLRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (stockSQLRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (stockSQLRows) Next() bool                                   { return false }
func (stockSQLRows) Scan(...any) error                            { return nil }
func (stockSQLRows) Values() ([]any, error)                       { return nil, nil }
func (stockSQLRows) RawValues() [][]byte                          { return nil }
func (stockSQLRows) Conn() *pgx.Conn                              { return nil }

type stockSQLDB struct {
	queries []string
	args    [][]any
}

func (*stockSQLDB) Begin(context.Context) (pgx.Tx, error) { panic("unexpected transaction") }
func (db *stockSQLDB) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	db.queries = append(db.queries, query)
	db.args = append(db.args, append([]any(nil), args...))
	return stockSQLRow(func(dest ...any) error { *dest[0].(*int64) = 0; return nil })
}
func (db *stockSQLDB) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	db.queries = append(db.queries, query)
	db.args = append(db.args, append([]any(nil), args...))
	return stockSQLRows{}, nil
}
func TestStockSearchSQLLikePayloadsRemainBoundData(t *testing.T) {
	for _, payload := range []string{`'`, `' OR 1=1 --`, `UNION SELECT`, `%`, `_`, `\`, `Robert'); SELECT 1;--`, `é ç İ 東京 '`} {
		t.Run(payload, func(t *testing.T) {
			db := &stockSQLDB{}
			_, err := NewRepository(db).List(context.Background(), Query{Page: 1, Limit: 40, Search: payload})
			if err != nil || len(db.queries) != 2 {
				t.Fatalf("queries=%d err=%v", len(db.queries), err)
			}
			want := "%" + escapeLike(payload) + "%"
			for index := range db.queries {
				if !reflect.DeepEqual(db.args[index][:2], []any{want, false}) {
					t.Fatalf("payload not bound: query=%q args=%#v", db.queries[index], db.args[index])
				}
			}
		})
	}
}
