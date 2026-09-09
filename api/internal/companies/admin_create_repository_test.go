package companies

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type createRow func(...any) error

func (r createRow) Scan(dest ...any) error { return r(dest...) }

type createTxStub struct {
	pgx.Tx
	rows                  []pgx.Row
	queries               []string
	args                  [][]any
	committed, rolledBack bool
	commitErr             error
}

func (t *createTxStub) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	t.queries = append(t.queries, sql)
	t.args = append(t.args, args)
	row := t.rows[0]
	t.rows = t.rows[1:]
	return row
}
func (t *createTxStub) Commit(context.Context) error { t.committed = true; return t.commitErr }
func (t *createTxStub) Rollback(context.Context) error {
	t.rolledBack = true
	if t.committed {
		return pgx.ErrTxClosed
	}
	return nil
}

type createBeginnerStub struct {
	tx    pgx.Tx
	err   error
	began bool
}

func (b *createBeginnerStub) Begin(context.Context) (pgx.Tx, error) {
	b.began = true
	return b.tx, b.err
}
func (b *createBeginnerStub) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (b *createBeginnerStub) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func TestAtomicRepositoryInsertsUserThenCompanyAndCommits(t *testing.T) {
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	tx := &createTxStub{rows: []pgx.Row{
		createRow(func(dest ...any) error {
			*dest[0].(*int64) = 42
			*dest[1].(**string) = nil
			*dest[2].(*string) = "login@example.invalid"
			*dest[3].(*string) = "Alice"
			*dest[4].(*string) = "Example"
			*dest[5].(**string) = nil
			*dest[6].(*bool) = true
			return nil
		}),
		createRow(func(dest ...any) error {
			*dest[0].(*int64) = 84
			*dest[1].(*string) = "Company"
			*dest[2].(**string) = nil
			*dest[3].(**string) = nil
			*dest[4].(*string) = "Rue"
			*dest[5].(*string) = "1000"
			*dest[6].(*string) = "Lausanne"
			*dest[7].(*string) = "Suisse"
			*dest[8].(*bool) = true
			*dest[9].(*time.Time) = now
			*dest[10].(*time.Time) = now
			return nil
		}),
	}}
	db := &createBeginnerStub{tx: tx}
	params := AtomicCreateParams{MainAccount: CreateMainAccountParams{Email: "login@example.invalid", PasswordHash: "fictitious-hash", FirstName: "Alice", LastName: "Example"}, Company: CreateCompanyParams{Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse"}}
	created, err := NewRepository(db).CreateCompanyWithMainAccount(context.Background(), params)
	if err != nil || created.ID != 84 || created.MainAccount.ID != 42 || !tx.committed || len(tx.queries) != 2 {
		t.Fatal("atomic create sequence")
	}
	if tx.args[0][2] != "fictitious-hash" || tx.args[1][7] != int64(42) || !tx.rolledBack {
		t.Fatal("safe parameters or deferred rollback")
	}
}

func TestAtomicRepositoryRollsBackAndMapsKnownConflicts(t *testing.T) {
	for _, test := range []struct {
		constraint string
		want       error
	}{
		{"uq_users_email_lower", ErrEmailAlreadyExists},
		{"users_customer_number_key", ErrCustomerNumberAlreadyUsed},
		{"unknown", nil},
	} {
		tx := &createTxStub{rows: []pgx.Row{createRow(func(...any) error {
			return &pgconn.PgError{Code: "23505", ConstraintName: test.constraint, Message: "private"}
		})}}
		_, err := NewRepository(&createBeginnerStub{tx: tx}).CreateCompanyWithMainAccount(context.Background(), AtomicCreateParams{})
		if test.want != nil && !errors.Is(err, test.want) {
			t.Fatal("known conflict")
		}
		if test.want == nil && (err == nil || err.Error() != "companies: insert main account failed") {
			t.Fatal("private error leaked")
		}
		if tx.committed || !tx.rolledBack {
			t.Fatal("failed transaction not rolled back")
		}
	}

	tx := &createTxStub{rows: []pgx.Row{
		createRow(func(dest ...any) error {
			*dest[0].(*int64) = 42
			*dest[1].(**string) = nil
			*dest[2].(*string) = "a@example.invalid"
			*dest[3].(*string) = "A"
			*dest[4].(*string) = "B"
			*dest[5].(**string) = nil
			*dest[6].(*bool) = true
			return nil
		}),
		createRow(func(...any) error { return errors.New("private second insert") }),
	}}
	_, err := NewRepository(&createBeginnerStub{tx: tx}).CreateCompanyWithMainAccount(context.Background(), AtomicCreateParams{})
	if err == nil || err.Error() != "companies: insert company failed" || tx.committed || !tx.rolledBack {
		t.Fatal("second insert rollback")
	}
}
