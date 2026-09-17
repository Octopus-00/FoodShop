package invoices

import (
	"context"
	"errors"
	"reflect"
	"strings"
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

func TestClientReaderUsesSharedSettlementProjectionForSupportedOwners(t *testing.T) {
	for _, test := range []struct {
		name, customerType, ownershipSQL string
	}{
		{name: "Individual", customerType: "INDIVIDUAL", ownershipSQL: "o.customer_user_id=$2"},
		{name: "Company main account", customerType: "COMPANY", ownershipSQL: "main_account_user_id=$2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &invoiceReaderDBDouble{row: invoiceAggregateRow("1000", "103", "897")}
			invoice, err := NewClientReader(db).GetByOrderID(context.Background(), ClientIdentity{
				UserID: 9, Role: "USER", CustomerType: test.customerType,
			}, 42)
			if err != nil {
				t.Fatal(err)
			}
			if invoice.CreditAppliedCents != "103" || invoice.AmountDueCents != "897" {
				t.Fatalf("settlement=%+v", invoice)
			}
			if !strings.Contains(db.rowQuery, test.ownershipSQL) || !strings.Contains(db.rowQuery, "i.credit_applied_cents::text") ||
				!reflect.DeepEqual(db.rowArgs, []any{int64(42), int64(9)}) {
				t.Fatalf("query=%q args=%#v", db.rowQuery, db.rowArgs)
			}
		})
	}
}

func TestClientInvoiceDTOExposesExactAggregateCreditSettlement(t *testing.T) {
	for _, test := range []struct {
		name, total, credit, due string
	}{
		{name: "without Credit Note", total: "1000", credit: "0", due: "1000"},
		{name: "partial", total: "1000", credit: "103", due: "897"},
		{name: "total", total: "1000", credit: "1000", due: "0"},
		{name: "NUMERIC 21 digits", total: "999999999999999999999", credit: "123456789012345678901", due: "876543210987654321098"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dto := clientInvoiceDTOFromDomain(Invoice{TotalHTCents: "900", TotalVATCents: "100",
				CashRoundingCents: "0", TotalTTCCents: test.total, CreditAppliedCents: test.credit,
				AmountDueCents: test.due, TTCRoundingPolicy: "CENT"})
			if dto.Totals.TotalHTCents != "900" || dto.Totals.TotalVATCents != "100" ||
				dto.Totals.CashRoundingCents != "0" || dto.Totals.TotalTTCCents != test.total ||
				dto.Totals.CreditAppliedCents != test.credit || dto.Totals.AmountDueCents != test.due ||
				dto.Totals.TTCRoundingPolicy != "CENT" {
				t.Fatalf("totals=%+v", dto.Totals)
			}
		})
	}
}

func TestClientInvoiceDTOExposesLinePricingSnapshots(t *testing.T) {
	weight := "1.500"
	dto := clientInvoiceDTOFromDomain(Invoice{Items: []Item{
		{ID: "1", ProductUnit: "KG", PricingModel: "PACKAGE_V2", PackageWeightKG: &weight},
		{ID: "2", ProductUnit: "G", PricingModel: "LEGACY"},
	}})
	if len(dto.Items) != 2 || dto.Items[0].PricingModel != "PACKAGE_V2" || dto.Items[0].PackageWeightKG == nil || *dto.Items[0].PackageWeightKG != "1.500" {
		t.Fatalf("PACKAGE_V2 item=%+v", dto.Items[0])
	}
	if dto.Items[1].PricingModel != "LEGACY" || dto.Items[1].PackageWeightKG != nil {
		t.Fatalf("LEGACY item=%+v", dto.Items[1])
	}
}
