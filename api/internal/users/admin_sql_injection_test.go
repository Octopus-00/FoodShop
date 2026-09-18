package users

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type adminSQLRows struct{}

type adminSQLRow func(...any) error

func (row adminSQLRow) Scan(dest ...any) error { return row(dest...) }

func (adminSQLRows) Close()                                       {}
func (adminSQLRows) Err() error                                   { return nil }
func (adminSQLRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (adminSQLRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (adminSQLRows) Next() bool                                   { return false }
func (adminSQLRows) Scan(...any) error                            { return nil }
func (adminSQLRows) Values() ([]any, error)                       { return nil, nil }
func (adminSQLRows) RawValues() [][]byte                          { return nil }
func (adminSQLRows) Conn() *pgx.Conn                              { return nil }

type adminSQLDB struct {
	queries []string
	args    [][]any
}

func (db *adminSQLDB) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	db.queries = append(db.queries, query)
	db.args = append(db.args, append([]any(nil), args...))
	return adminSQLRow(func(dest ...any) error { *dest[0].(*int64) = 0; return nil })
}
func (db *adminSQLDB) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	db.queries = append(db.queries, query)
	db.args = append(db.args, append([]any(nil), args...))
	return adminSQLRows{}, nil
}

func TestAdminUserSearchSQLLikePayloadsRemainBoundData(t *testing.T) {
	payloads := []string{`'`, `''`, `' OR 1=1 --`, `" ; --`, `UNION SELECT`, `%`, `_`, `\`, `Robert'); SELECT 1;--`, `é ç İ 東京 '`}
	for _, payload := range payloads {
		t.Run(payload, func(t *testing.T) {
			db := &adminSQLDB{}
			_, err := NewRepository(db).ListAdmin(context.Background(), AdminListInput{Page: 1, Limit: 40, Search: payload})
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
				if !reflect.DeepEqual(db.args[index][:4], []any{want, "", "", (*bool)(nil)}) {
					t.Fatalf("payload not bound: query=%q args=%#v", db.queries[index], db.args[index])
				}
			}
		})
	}
}
