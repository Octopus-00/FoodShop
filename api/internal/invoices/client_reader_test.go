package invoices

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type clientInvoiceExecutorDouble struct{ calls int }

func (executor *clientInvoiceExecutorDouble) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	executor.calls++
	return pgconn.CommandTag{}, nil
}

func (executor *clientInvoiceExecutorDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	executor.calls++
	return nil, nil
}

func (executor *clientInvoiceExecutorDouble) QueryRow(context.Context, string, ...any) pgx.Row {
	executor.calls++
	return nil
}

func TestClientReaderRejectsEmployeeWithoutQuerying(t *testing.T) {
	executor := &clientInvoiceExecutorDouble{}
	reader := NewClientReader(executor)

	_, err := reader.GetByOrderID(context.Background(), ClientIdentity{
		UserID:       42,
		Role:         "EMPLOYEE",
		CustomerType: "INDIVIDUAL",
	}, 42)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	if executor.calls != 0 {
		t.Fatalf("Employee invoice lookup queried the database %d times", executor.calls)
	}
}
