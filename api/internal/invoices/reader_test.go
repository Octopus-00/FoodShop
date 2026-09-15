package invoices

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type invoiceRowDouble func(...any) error

func (row invoiceRowDouble) Scan(destinations ...any) error { return row(destinations...) }

type emptyInvoiceRows struct{}

func (*emptyInvoiceRows) Close()                                       {}
func (*emptyInvoiceRows) Err() error                                   { return nil }
func (*emptyInvoiceRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (*emptyInvoiceRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (*emptyInvoiceRows) Next() bool                                   { return false }
func (*emptyInvoiceRows) Scan(...any) error                            { return nil }
func (*emptyInvoiceRows) Values() ([]any, error)                       { return nil, nil }
func (*emptyInvoiceRows) RawValues() [][]byte                          { return nil }
func (*emptyInvoiceRows) Conn() *pgx.Conn                              { return nil }

type invoiceReaderDBDouble struct {
	row        pgx.Row
	rowQuery   string
	rowArgs    []any
	queryCalls int
}

func (*invoiceReaderDBDouble) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (db *invoiceReaderDBDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	db.queryCalls++
	return &emptyInvoiceRows{}, nil
}

func (db *invoiceReaderDBDouble) QueryRow(_ context.Context, query string, arguments ...any) pgx.Row {
	db.rowQuery = query
	db.rowArgs = append([]any(nil), arguments...)
	return db.row
}

func invoiceAggregateRow(total, credit, due string) pgx.Row {
	return invoiceRowDouble(func(destinations ...any) error {
		if len(destinations) != 40 {
			return &invoiceScanCountError{got: len(destinations)}
		}
		invoiceDate := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
		createdAt := time.Date(2026, 9, 15, 10, 0, 0, 123, time.UTC)
		*destinations[0].(*int64) = 71
		*destinations[1].(*int64) = 42
		*destinations[2].(*string) = "INV-42"
		*destinations[3].(*string) = "FS-42"
		*destinations[4].(*time.Time) = invoiceDate
		*destinations[5].(*time.Time) = createdAt
		*destinations[6].(*string) = "FoodShop"
		*destinations[7].(*string) = "Rue 1"
		*destinations[8].(*string) = "1000"
		*destinations[9].(*string) = "Lausanne"
		*destinations[10].(*string) = "CH"
		*destinations[13].(*string) = "seller@example.invalid"
		*destinations[14].(*string) = "+41000"
		customer := "Client"
		*destinations[18].(**string) = &customer
		*destinations[21].(*string) = "Rue client"
		*destinations[22].(*string) = "2000"
		*destinations[23].(*string) = "Neuchâtel"
		*destinations[24].(*string) = "CH"
		*destinations[25].(*string) = "INVOICE"
		*destinations[26].(*string) = "PENDING"
		*destinations[27].(*string) = "VALIDATED"
		*destinations[28].(*string) = DocumentPolicyStandardV1
		*destinations[29].(*string) = "900"
		*destinations[30].(*string) = "100"
		*destinations[31].(*string) = "0"
		*destinations[32].(*string) = total
		*destinations[33].(*string) = credit
		*destinations[34].(*string) = due
		*destinations[35].(*string) = "CENT"
		*destinations[36].(*bool) = true
		return nil
	})
}

type invoiceScanCountError struct{ got int }

func (err *invoiceScanCountError) Error() string { return "unexpected invoice scan destination count" }

func TestReaderLoadsPersistedCreditSettlementExactly(t *testing.T) {
	tests := []struct {
		name, total, credit, due string
	}{
		{name: "without Credit Note", total: "1000", credit: "0", due: "1000"},
		{name: "partial Credit Note", total: "1000", credit: "103", due: "897"},
		{name: "fully covered", total: "1000", credit: "1000", due: "0"},
		{name: "NUMERIC 21 digits", total: "999999999999999999999", credit: "123456789012345678901", due: "876543210987654321098"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := &invoiceReaderDBDouble{row: invoiceAggregateRow(test.total, test.credit, test.due)}
			invoice, err := NewReader(db).GetByOrderID(context.Background(), 42)
			if err != nil {
				t.Fatal(err)
			}
			if invoice.TotalHTCents != "900" || invoice.TotalVATCents != "100" || invoice.CashRoundingCents != "0" ||
				invoice.TotalTTCCents != test.total || invoice.CreditAppliedCents != test.credit || invoice.AmountDueCents != test.due ||
				invoice.TTCRoundingPolicy != "CENT" {
				t.Fatalf("Invoice settlement incorrect: %+v", invoice)
			}
			if !strings.Contains(db.rowQuery, "i.credit_applied_cents::text") ||
				!strings.Contains(db.rowQuery, "i.amount_due_cents::text") ||
				!reflect.DeepEqual(db.rowArgs, []any{int64(42)}) || db.queryCalls != 3 {
				t.Fatalf("reader projection incorrect: query=%q args=%#v queries=%d", db.rowQuery, db.rowArgs, db.queryCalls)
			}
		})
	}
}

func TestMapPDFArtifactAcceptsAbsentAndCompleteStates(t *testing.T) {
	var invoice Invoice
	if err := mapPDFArtifact(&invoice, nil, nil, nil); err != nil || invoice.PDF != nil {
		t.Fatalf("artefact absent incorrect: %#v %v", invoice.PDF, err)
	}

	path, version := "invoices/opaque.pdf", "invoice-v1"
	hash := bytes.Repeat([]byte{7}, 32)
	if err := mapPDFArtifact(&invoice, &path, hash, &version); err != nil {
		t.Fatal(err)
	}
	if invoice.PDF == nil || invoice.PDF.Path != path || invoice.PDF.TemplateVersion != version ||
		!bytes.Equal(invoice.PDF.SHA256[:], hash) {
		t.Fatalf("artefact complet incorrect: %#v", invoice.PDF)
	}
}

func TestMapPDFArtifactRejectsPartialOrInvalidStates(t *testing.T) {
	path, version := "invoices/opaque.pdf", "invoice-v1"
	empty, spaces := "", "   "
	validHash := bytes.Repeat([]byte{7}, 32)
	tests := []struct {
		name    string
		path    *string
		hash    []byte
		version *string
	}{
		{"path only", &path, nil, nil},
		{"hash only", nil, validHash, nil},
		{"version only", nil, nil, &version},
		{"short hash", &path, bytes.Repeat([]byte{7}, 31), &version},
		{"long hash", &path, bytes.Repeat([]byte{7}, 33), &version},
		{"empty path", &empty, validHash, &version},
		{"space path", &spaces, validHash, &version},
		{"empty version", &path, validHash, &empty},
		{"space version", &path, validHash, &spaces},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := mapPDFArtifact(&Invoice{}, test.path, test.hash, test.version); err == nil {
				t.Fatal("état PDF incohérent accepté")
			}
		})
	}
}
