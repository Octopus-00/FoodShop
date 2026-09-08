package users

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type adminCreateDBStub struct {
	sql  string
	args []interface{}
	row  pgx.Row
}

func (s *adminCreateDBStub) QueryRow(_ context.Context, sql string, args ...interface{}) pgx.Row {
	s.sql, s.args = sql, args
	return s.row
}

type adminCreateRow func(...interface{}) error

func (r adminCreateRow) Scan(dest ...interface{}) error { return r(dest...) }

func TestCreateAdminUserReturnsSafeProjection(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	db := &adminCreateDBStub{row: adminCreateRow(func(dest ...interface{}) error {
		values := []interface{}{int64(42), (*string)(nil), "user@example.invalid", "Alice", "Exemple", (*string)(nil), CustomerIndividual, RoleUser, stringPointer("Rue"), stringPointer("1000"), stringPointer("Lausanne"), stringPointer("Suisse"), true, now, now}
		for index, value := range values {
			switch target := dest[index].(type) {
			case *int64:
				*target = value.(int64)
			case *string:
				*target = value.(string)
			case **string:
				*target = value.(*string)
			case *bool:
				*target = value.(bool)
			case *time.Time:
				*target = value.(time.Time)
			default:
				t.Fatal("unexpected scan destination")
			}
		}
		return nil
	})}
	params := AdminCreateParams{Role: RoleUser, CustomerType: CustomerIndividual, Email: "user@example.invalid", PasswordHash: "fictitious-hash", FirstName: "Alice", LastName: "Exemple"}
	created, err := NewRepository(db).CreateAdminUser(context.Background(), params)
	if err != nil || created.ID != 42 || created.Email != params.Email || !created.Active {
		t.Fatal("created user projection")
	}
	if len(db.args) != 12 || db.args[1] != params.Email || db.args[2] != params.PasswordHash {
		t.Fatal("parameterized INSERT arguments")
	}
}

func TestCreateAdminUserMapsOnlyKnownUniqueConstraints(t *testing.T) {
	for _, test := range []struct {
		constraint string
		want       error
	}{
		{"uq_users_email_lower", ErrEmailAlreadyExists},
		{"users_customer_number_key", ErrCustomerNumberAlreadyExists},
		{"future_unique", nil},
	} {
		db := &adminCreateDBStub{row: adminCreateRow(func(...interface{}) error {
			return &pgconn.PgError{Code: "23505", ConstraintName: test.constraint, Message: "private SQL detail"}
		})}
		_, err := NewRepository(db).CreateAdminUser(context.Background(), AdminCreateParams{})
		if test.want != nil && !errors.Is(err, test.want) {
			t.Fatal("known conflict not mapped")
		}
		if test.want == nil && (err == nil || errors.Is(err, ErrEmailAlreadyExists) || errors.Is(err, ErrCustomerNumberAlreadyExists) || err.Error() != "users: create admin user: database query failed") {
			t.Fatal("unknown conflict leaked or misclassified")
		}
	}
}

func stringPointer(value string) *string { return &value }
