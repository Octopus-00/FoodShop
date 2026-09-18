package companies

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type companySQLRow func(...any) error

func (row companySQLRow) Scan(dest ...any) error { return row(dest...) }

type companySQLRows struct{}

func (companySQLRows) Close()                                       {}
func (companySQLRows) Err() error                                   { return nil }
func (companySQLRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (companySQLRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (companySQLRows) Next() bool                                   { return false }
func (companySQLRows) Scan(...any) error                            { return nil }
func (companySQLRows) Values() ([]any, error)                       { return nil, nil }
func (companySQLRows) RawValues() [][]byte                          { return nil }
func (companySQLRows) Conn() *pgx.Conn                              { return nil }

type companySQLDB struct {
	queries []string
	args    [][]any
}

func (db *companySQLDB) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	db.queries = append(db.queries, query)
	db.args = append(db.args, append([]any(nil), args...))
	return companySQLRow(func(dest ...any) error { *dest[0].(*int64) = 0; return nil })
}
func (db *companySQLDB) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	db.queries = append(db.queries, query)
	db.args = append(db.args, append([]any(nil), args...))
	return companySQLRows{}, nil
}
func TestCompanySearchSQLLikePayloadsRemainBoundData(t *testing.T) {
	for _, payload := range []string{`'`, `' OR 1=1 --`, `UNION SELECT`, `%`, `_`, `\`, `Robert'); SELECT 1;--`, `é ç İ 東京 '`} {
		t.Run(payload, func(t *testing.T) {
			db := &companySQLDB{}
			_, err := NewRepository(db).List(context.Background(), ListInput{Page: 1, Limit: 40, Search: payload})
			if err != nil || len(db.queries) != 2 {
				t.Fatalf("queries=%d err=%v", len(db.queries), err)
			}
			want := payload
			if payload == `%` {
				want = `\%`
			}
			if payload == `_` {
				want = `\_`
			}
			if payload == `\` {
				want = `\\`
			}
			for index := range db.queries {
				if !reflect.DeepEqual(db.args[index][:2], []any{want, (*bool)(nil)}) {
					t.Fatalf("payload not bound: query=%q args=%#v", db.queries[index], db.args[index])
				}
			}
		})
	}
}
