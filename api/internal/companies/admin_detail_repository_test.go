package companies

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type detailDBStub struct {
	rows    []pgx.Row
	queries []string
	args    [][]any
}

func (d *detailDBStub) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.queries = append(d.queries, sql)
	d.args = append(d.args, args)
	row := d.rows[0]
	d.rows = d.rows[1:]
	return row
}

func (d *detailDBStub) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }

func companyDetailRow(id, accountID int64, updated time.Time) pgx.Row {
	return createRow(func(dest ...any) error {
		*dest[0].(*int64) = id
		*dest[1].(*string) = "Company"
		*dest[2].(**string) = nil
		*dest[3].(**string) = nil
		*dest[4].(*string) = "Rue"
		*dest[5].(*string) = "1000"
		*dest[6].(*string) = "Lausanne"
		*dest[7].(*string) = "Suisse"
		*dest[8].(*bool) = true
		*dest[9].(*time.Time) = updated.Add(-time.Hour)
		*dest[10].(*time.Time) = updated
		*dest[11].(*int64) = accountID
		*dest[12].(**string) = nil
		*dest[13].(*string) = "login@example.invalid"
		*dest[14].(*string) = "Alice"
		*dest[15].(*string) = "Example"
		*dest[16].(**string) = nil
		*dest[17].(*bool) = true
		return nil
	})
}

func TestDetailRepositoryUsesExplicitJoinAndCompanyOnlyUpdate(t *testing.T) {
	now := time.Now().UTC()
	db := &detailDBStub{rows: []pgx.Row{companyDetailRow(7, 9, now), companyDetailRow(7, 9, now.Add(time.Microsecond))}}
	repository := NewRepository(db)
	if company, err := repository.GetCompanyByID(context.Background(), 7); err != nil || company.MainAccount.ID != 9 {
		t.Fatal("detail")
	}
	params := UpdateParams{Name: "New", Address: "Rue", PostalCode: "1", Locality: "L", Country: "C", ExpectedUpdatedAt: now}
	if _, err := repository.UpdateCompany(context.Background(), 7, params); err != nil {
		t.Fatal("update")
	}
	if len(db.queries) != 2 || strings.Contains(strings.ToLower(db.queries[0]), "select *") ||
		!strings.Contains(db.queries[0], "JOIN users") || !strings.Contains(db.queries[1], "UPDATE companies") ||
		strings.Contains(db.queries[1], "UPDATE users") || strings.Contains(db.queries[1], "active=") ||
		strings.Contains(db.queries[1], "main_account_user_id=") || !strings.Contains(db.queries[1], "GREATEST") {
		t.Fatal("query scope")
	}
}

func TestDetailRepositoryDistinguishesNotFoundAndStale(t *testing.T) {
	for _, test := range []struct {
		exists   bool
		expected error
	}{{false, ErrCompanyNotFound}, {true, ErrCompanyStale}} {
		db := &detailDBStub{rows: []pgx.Row{
			createRow(func(...any) error { return pgx.ErrNoRows }),
			createRow(func(dest ...any) error { *dest[0].(*bool) = test.exists; return nil }),
		}}
		_, err := NewRepository(db).UpdateCompany(context.Background(), 1, UpdateParams{})
		if !errors.Is(err, test.expected) {
			t.Fatal("stale distinction")
		}
	}
}
