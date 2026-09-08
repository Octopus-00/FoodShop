package profile

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type rowStub struct {
	values []interface{}
	err    error
}

func (r rowStub) Scan(destinations ...any) error {
	if r.err != nil {
		return r.err
	}
	for i, value := range r.values {
		switch destination := destinations[i].(type) {
		case **string:
			if value == nil {
				*destination = nil
			} else {
				text := value.(string)
				*destination = &text
			}
		case *string:
			*destination = value.(string)
		}
	}
	return nil
}

type dbStub struct {
	query string
	args  []interface{}
	row   pgx.Row
}

func (d *dbStub) QueryRow(_ context.Context, query string, args ...interface{}) pgx.Row {
	d.query, d.args = query, args
	return d.row
}

func TestRepositoryFindByUserIDSelectsOnlyProfileProjection(t *testing.T) {
	db := &dbStub{row: rowStub{values: []interface{}{
		"C-42", "Ada", "Lovelace", "ada@example.invalid", nil,
		"Rue 1", "1000", nil, "CH",
	}}}
	result, err := NewRepository(db).FindByUserID(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(db.args) != 1 || db.args[0] != int64(42) || !strings.Contains(db.query, "WHERE id = $1") {
		t.Fatalf("unexpected query or arguments: %q %#v", db.query, db.args)
	}
	for _, forbidden := range []string{"password_hash", "active", "created_at", "updated_at", "SELECT *"} {
		if strings.Contains(db.query, forbidden) {
			t.Fatalf("query exposes forbidden field %q", forbidden)
		}
	}
	if result.CustomerNumber == nil || *result.CustomerNumber != "C-42" || result.Phone != nil || result.Locality != nil {
		t.Fatalf("unexpected nullable mapping: %#v", result)
	}
}

func TestRepositoryMapsAbsenceAndMasksTechnicalError(t *testing.T) {
	if _, err := NewRepository(&dbStub{row: rowStub{err: pgx.ErrNoRows}}).FindByUserID(context.Background(), 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("absence = %v", err)
	}
	private := errors.New("private SQL detail")
	_, err := NewRepository(&dbStub{row: rowStub{err: private}}).FindByUserID(context.Background(), 1)
	if err == nil || !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
		t.Fatalf("technical error was not safely wrapped: %v", err)
	}
}
