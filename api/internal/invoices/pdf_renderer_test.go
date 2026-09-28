package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"reflect"
	"testing"
	"time"

	"foodshop/api/internal/storage"
	"github.com/signintech/gopdf"
)

type rendererLogoStore struct{ data []byte }

func (store rendererLogoStore) Open(context.Context, string) (storage.OpenedImage, error) {
	return storage.OpenedImage{Content: &rendererReadSeekCloser{Reader: bytes.NewReader(store.data)}, Size: int64(len(store.data))}, nil
}

type rendererReadSeekCloser struct{ *bytes.Reader }

func (*rendererReadSeekCloser) Close() error { return nil }

// Ces tests comparent un rendu déterministe tout en variant pagination, Unicode et snapshots
// financiers. Les totaux autoritaires doivent être affichés sans recalcul par le renderer.
func TestPDFRendererSimpleUnicodeDeterministicInvoice(t *testing.T) {
	invoice := rendererInvoice(1)
	invoice.Seller.Address = "Place de l’ancien-port 4"
	invoice.Items[0].ProductName = "Crème brûlée, Café et Œufs"
	renderer := NewPDFRenderer(nil)
	first, err := renderer.Render(context.Background(), invoice)
	if err != nil {
		t.Fatal(err)
	}
	second, err := renderer.Render(context.Background(), invoice)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(first, []byte("%PDF")) || !bytes.Equal(first, second) || pdfPageCount(first) != 1 {
		t.Fatalf("PDF invalide, non déterministe ou nombre de pages incorrect: bytes=%d pages=%d", len(first), pdfPageCount(first))
	}
}

func TestPDFRendererSupports150ItemsAndLongText(t *testing.T) {
	invoice := rendererInvoice(150)
	invoice.CustomerName = stringPointer(stringsRepeat("Société très longue ", 8))
	invoice.BillingAddress = stringsRepeat("Avenue particulièrement longue ", 5)
	invoice.Items[0].ProductName = stringsRepeat("Produit alimentaire avec un nom très long ", 6)
	data, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
	if err != nil {
		t.Fatal(err)
	}
	if pages := pdfPageCount(data); pages < 2 {
		t.Fatalf("facture 150 lignes non paginée: %d page", pages)
	}
}

func TestPDFRendererCompanyPackagingV2IsDeterministicAndPreservesFinancialData(t *testing.T) {
	invoice := companyPackagingInvoice("DELIVERED")
	invoice.PackagingLines[1].Name = "G1 — réutilisable"
	before := invoice
	first, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) || !bytes.HasPrefix(first, []byte("%PDF")) {
		t.Fatal("invoice-v2 must be a deterministic PDF")
	}
	if !reflect.DeepEqual(invoice, before) {
		t.Fatal("rendering changed the invoice snapshot or financial values")
	}
	if invoice.PackagingLines[1].DeliveredQuantity != 0 || invoice.PackagingLines[1].ReturnedQuantity != 0 {
		t.Fatal("zero packaging quantities were not preserved")
	}
}

func TestPackagingPDFRowsKeepOnlyPositiveQuantitiesAndTheirBusinessStatus(t *testing.T) {
	for _, test := range []struct {
		name     string
		lines    []InvoicePackagingLine
		expected []packagingPDFRow
	}{
		{name: "zero quantities", lines: []InvoicePackagingLine{{Name: "IFCO LL"}, {Name: "G1"}}, expected: []packagingPDFRow{}},
		{name: "delivered only", lines: []InvoicePackagingLine{{Name: "IFCO LL", DeliveredQuantity: 2}},
			expected: []packagingPDFRow{{name: "IFCO LL", status: "Livré", quantity: 2}}},
		{name: "returned only", lines: []InvoicePackagingLine{{Name: "Palette", ReturnedQuantity: 1}},
			expected: []packagingPDFRow{{name: "Palette", status: "Retour", quantity: 1}}},
		{name: "mixed", lines: []InvoicePackagingLine{{Name: "IFCO LL", DeliveredQuantity: 2}, {Name: "Palette", ReturnedQuantity: 1}},
			expected: []packagingPDFRow{{name: "IFCO LL", status: "Livré", quantity: 2}, {name: "Palette", status: "Retour", quantity: 1}}},
		{name: "same packaging in both statuses", lines: []InvoicePackagingLine{{Name: "IFCO LL", DeliveredQuantity: 3, ReturnedQuantity: 1}},
			expected: []packagingPDFRow{{name: "IFCO LL", status: "Livré", quantity: 3}, {name: "IFCO LL", status: "Retour", quantity: 1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if rows := packagingPDFRows(test.lines); !reflect.DeepEqual(rows, test.expected) {
				t.Fatalf("rows=%#v expected=%#v", rows, test.expected)
			}
		})
	}
	if columns := []string{packagingColumns[0].name, packagingColumns[1].name, packagingColumns[2].name}; !reflect.DeepEqual(columns, []string{"Emballage", "Statut", "Quantité"}) {
		t.Fatalf("columns=%v", columns)
	}
	if packagingColumns[0].align != gopdf.Left || packagingColumns[1].align != gopdf.Left || packagingColumns[2].align != gopdf.Center {
		t.Fatalf("column alignments=%v,%v,%v", packagingColumns[0].align, packagingColumns[1].align, packagingColumns[2].align)
	}
}

func TestPDFRendererOmitsEmptyPackagingSectionAndKeepsInvoice12214FixtureOnOnePage(t *testing.T) {
	invoice := companyPackagingInvoice("DELIVERED")
	invoice.InvoiceNumber = "INV-20260917-PL1PAG"
	invoice.OrderNumber = "FS-20260917-R3FMGX"
	invoice.InvoiceDate = time.Date(2026, 9, 17, 0, 0, 0, 0, time.UTC)
	weight := "1.500"
	invoice.Items = []Item{
		{ID: "1", ProductReference: "P166683", ProductName: "Produit KG", ProductUnit: "KG", Quantity: "3.000", UnitPriceCents: "3200", VATRate: "2.60", TotalHTCents: "14400", TotalVATCents: "374", TotalTTCCents: "14774", PricingModel: "PACKAGE_V2", PackageWeightKG: &weight},
		{ID: "2", ProductReference: "P166684", ProductName: "Produit COLIS", ProductUnit: "COLIS", Quantity: "4.000", UnitPriceCents: "2195", VATRate: "2.60", TotalHTCents: "8780", TotalVATCents: "228", TotalTTCCents: "9008", PricingModel: "PACKAGE_V2"},
	}
	invoice.TotalHTCents, invoice.TotalVATCents = "23180", "603"
	invoice.CashRoundingCents, invoice.TotalTTCCents = "2", "23785"
	invoice.CreditAppliedCents, invoice.AmountDueCents = "0", "23785"
	invoice.TTCRoundingPolicy = "CASH_0_05"
	invoice.VAT = []VATSummary{{Rate: "2.60", TaxableBaseCents: "23180", VATCents: "603"}}
	for index := range invoice.PackagingLines {
		invoice.PackagingLines[index].DeliveredQuantity = 0
		invoice.PackagingLines[index].ReturnedQuantity = 0
	}
	if rows := packagingPDFRows(invoice.PackagingLines); len(rows) != 0 {
		t.Fatalf("zero packaging rows=%#v", rows)
	}
	if y, err := drawPackaging(&gopdf.GoPdf{}, 412, invoice.PackagingLines); err != nil || y != 412 {
		t.Fatalf("empty section y=%v err=%v", y, err)
	}
	data, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
	if err != nil || pdfPageCount(data) != 1 {
		t.Fatalf("Invoice 12214 equivalent PDF: pages=%d err=%v", pdfPageCount(data), err)
	}
}

func TestPDFRendererCompanyPackagingV2SupportsManyLongSnapshotNamesAndPagination(t *testing.T) {
	invoice := companyPackagingInvoice("DELIVERED")
	invoice.Items = rendererInvoice(145).Items
	invoice.PackagingLines = nil
	for index := range 12 {
		invoice.PackagingLines = append(invoice.PackagingLines, InvoicePackagingLine{
			PackagingTypeID:   int64(index + 1),
			Name:              fmt.Sprintf("Emballage réutilisable très long n° %02d — Zürich Genève Lausanne", index+1),
			UnitValueCents:    1 + index*449,
			SortOrder:         10 + index,
			DeliveredQuantity: int64(index),
			ReturnedQuantity:  int64(index / 2),
		})
	}
	data, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
	if err != nil {
		t.Fatal(err)
	}
	if pages := pdfPageCount(data); pages < 3 {
		t.Fatalf("invoice-v2 pagination missing: %d pages", pages)
	}
}

func TestPDFRendererCashRoundingVariantsAreDeterministic(t *testing.T) {
	for _, policy := range []string{DocumentPolicyStandardV1, DocumentPolicyCompanyPackagingV2} {
		for _, delta := range []string{"2", "-2", "0"} {
			t.Run(policy+"/"+delta, func(t *testing.T) {
				invoice := rendererInvoice(145)
				if policy == DocumentPolicyCompanyPackagingV2 {
					invoice = companyPackagingInvoice("DELIVERED")
					invoice.Items = rendererInvoice(145).Items
				}
				invoice.TTCRoundingPolicy = "CASH_0_05"
				invoice.CashRoundingCents = delta
				invoice.Items[0].ProductName = "Crème brûlée — Zürich"
				first, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
				if err != nil {
					t.Fatal(err)
				}
				second, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
				if err != nil || !bytes.Equal(first, second) || pdfPageCount(first) < 2 {
					t.Fatalf("PDF invalide, non déterministe ou non paginé: err=%v pages=%d", err, pdfPageCount(first))
				}
				if showCashRounding(invoice) != (delta != "0") {
					t.Fatalf("visibilité delta=%s", delta)
				}
			})
		}
	}
}

func TestPDFRendererRejectsInvalidCompanyPackagingSnapshots(t *testing.T) {
	for name, mutate := range map[string]func(*Invoice){
		"missing": func(invoice *Invoice) { invoice.PackagingLines = nil },
		"duplicate": func(invoice *Invoice) {
			invoice.PackagingLines[1].PackagingTypeID = invoice.PackagingLines[0].PackagingTypeID
		},
		"blank name":        func(invoice *Invoice) { invoice.PackagingLines[0].Name = " " },
		"negative value":    func(invoice *Invoice) { invoice.PackagingLines[0].UnitValueCents = -1 },
		"negative quantity": func(invoice *Invoice) { invoice.PackagingLines[0].DeliveredQuantity = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			invoice := companyPackagingInvoice("DELIVERED")
			mutate(&invoice)
			if _, err := NewPDFRenderer(nil).Render(context.Background(), invoice); !errors.Is(err, ErrPDFInvariant) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestPDFRendererSupportsAbsentAndPresentSellerIdentifiers(t *testing.T) {
	absent := rendererInvoice(1)
	if _, err := NewPDFRenderer(nil).Render(context.Background(), absent); err != nil {
		t.Fatal(err)
	}
	uid, vat := "CHE-123.456.789", "CHE-123.456.789 TVA"
	present := rendererInvoice(1)
	present.Seller.UID, present.Seller.VATNumber = &uid, &vat
	if _, err := NewPDFRenderer(nil).Render(context.Background(), present); err != nil {
		t.Fatal(err)
	}
}

func TestPDFRendererAcceptsPNGAndJPEGLogoAndRejectsMismatch(t *testing.T) {
	for _, format := range []string{"png", "jpeg"} {
		t.Run(format, func(t *testing.T) {
			data := testLogo(t, format)
			hash := sha256.Sum256(data)
			path := "seller/logo." + format
			invoice := rendererInvoice(1)
			invoice.Seller.LogoPath, invoice.Seller.LogoSHA256 = &path, &hash
			if _, err := NewPDFRenderer(rendererLogoStore{data: data}).Render(context.Background(), invoice); err != nil {
				t.Fatal(err)
			}
			bad := hash
			bad[0]++
			invoice.Seller.LogoSHA256 = &bad
			if _, err := NewPDFRenderer(rendererLogoStore{data: data}).Render(context.Background(), invoice); err != ErrSellerLogoMissing {
				t.Fatalf("mismatch logo: %v", err)
			}
		})
	}
}

func TestPDFFormattersStayExact(t *testing.T) {
	for input, expected := range map[string]string{"2.000": "2", "2.500": "2.5", "0.125": "0.125"} {
		if got := formatQuantity(input); got != expected {
			t.Fatalf("quantity %s = %s", input, got)
		}
	}
	for input, expected := range map[string]string{"0": "CHF 0.00", "1": "CHF 0.01", "320": "CHF 3.20", "450": "CHF 4.50", "1000": "CHF 10.00", "1700": "CHF 17.00", "6551": "CHF 65.51", "8000": "CHF 80.00"} {
		if got := formatMoney(input); got != expected {
			t.Fatalf("money %s = %s", input, got)
		}
	}
	for input, expected := range map[string]string{"-2": "-0.02 CHF", "0": "0.00 CHF", "2": "+0.02 CHF"} {
		if got := formatCashRounding(input); got != expected {
			t.Fatalf("cash rounding %s = %s", input, got)
		}
	}
	for input, expected := range map[string]string{"8.10": "8.10 %", "2.60": "2.60 %"} {
		if got := formatVAT(input); got != expected {
			t.Fatalf("VAT %s = %s", input, got)
		}
	}
}

func TestPDFItemDisplayPreservesLegacyAndExplainsPackageV2(t *testing.T) {
	weight := "1.500"
	kg, err := invoiceItemPDFDisplay(Item{PricingModel: "PACKAGE_V2", ProductUnit: "KG", Quantity: "2.000", UnitPriceCents: "3500", PackageWeightKG: &weight})
	if err != nil || kg.quantity != "2" || kg.price != "CHF 35.00/kg" || !reflect.DeepEqual(kg.details, []string{"Poids : 1.5 kg", "Poids total : 3 kg"}) {
		t.Fatalf("PACKAGE_V2 KG display=%+v err=%v", kg, err)
	}
	discrete, err := invoiceItemPDFDisplay(Item{PricingModel: "PACKAGE_V2", ProductUnit: "COLIS", Quantity: "2.000", UnitPriceCents: "2500"})
	if err != nil || discrete.quantity != "2" || discrete.price != "CHF 25.00/colis" || len(discrete.details) != 0 {
		t.Fatalf("PACKAGE_V2 COLIS display=%+v err=%v", discrete, err)
	}
	legacy, err := invoiceItemPDFDisplay(Item{PricingModel: "LEGACY", ProductUnit: "KG", Quantity: "1.500", UnitPriceCents: "3500"})
	if err != nil || legacy.quantity != "1.5 kg" || legacy.price != "CHF 35.00" || len(legacy.details) != 0 {
		t.Fatalf("LEGACY display=%+v err=%v", legacy, err)
	}
}

func TestPDFRendererUsesPackageV2SnapshotsWithoutChangingAuthoritativeTotal(t *testing.T) {
	invoice := rendererInvoice(1)
	weight := "1.500"
	invoice.Items[0] = Item{ID: "1", ProductReference: "AIL", ProductName: "Ail AGLIONE x7", ProductUnit: "KG",
		Quantity: "2.000", UnitPriceCents: "3500", VATRate: "8.10", TotalHTCents: "10500",
		PricingModel: "PACKAGE_V2", PackageWeightKG: &weight}
	data, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("PACKAGE_V2 PDF invalid: bytes=%d err=%v", len(data), err)
	}
	if invoice.Items[0].TotalHTCents != "10500" {
		t.Fatal("renderer changed the authoritative line total")
	}
}

func TestInvoiceTotalLinesExposeAuthoritativeSettlementAmounts(t *testing.T) {
	tests := []struct {
		name                  string
		credit, due           string
		cashPolicy, cashDelta string
		expected              []invoiceTotalLine
	}{
		{name: "without Credit Note", credit: "0", due: "1000", expected: []invoiceTotalLine{
			{label: "Total HT", value: "CHF 9.00"},
			{label: "Total TVA", value: "CHF 1.00"},
			{label: "TOTAL TTC", value: "CHF 10.00", boxed: true},
		}},
		{name: "partial Credit Note", credit: "103", due: "897", expected: []invoiceTotalLine{
			{label: "Total HT", value: "CHF 9.00"},
			{label: "Total TVA", value: "CHF 1.00"},
			{label: "TOTAL TTC", value: "CHF 10.00", boxed: true},
			{label: "Avoir appliqué", value: "-CHF 1.03"},
			{label: "NET À PAYER", value: "CHF 8.97", boxed: true},
		}},
		{name: "fully covered", credit: "1000", due: "0", expected: []invoiceTotalLine{
			{label: "Total HT", value: "CHF 9.00"},
			{label: "Total TVA", value: "CHF 1.00"},
			{label: "TOTAL TTC", value: "CHF 10.00", boxed: true},
			{label: "Avoir appliqué", value: "-CHF 10.00"},
			{label: "NET À PAYER", value: "CHF 0.00", boxed: true},
		}},
		{name: "large NUMERIC 21 digits", credit: "123456789012345678901", due: "876543210987654321098", expected: []invoiceTotalLine{
			{label: "Total HT", value: "CHF 9.00"},
			{label: "Total TVA", value: "CHF 1.00"},
			{label: "TOTAL TTC", value: "CHF 10.00", boxed: true},
			{label: "Avoir appliqué", value: "-CHF 1234567890123456789.01"},
			{label: "NET À PAYER", value: "CHF 8765432109876543210.98", boxed: true},
		}},
		{name: "cash rounding stays before settlement", credit: "103", due: "897", cashPolicy: "CASH_0_05", cashDelta: "2", expected: []invoiceTotalLine{
			{label: "Total HT", value: "CHF 9.00"},
			{label: "Total TVA", value: "CHF 1.00"},
			{label: "Arrondi", value: "+0.02 CHF"},
			{label: "TOTAL TTC", value: "CHF 10.00", boxed: true},
			{label: "Avoir appliqué", value: "-CHF 1.03"},
			{label: "NET À PAYER", value: "CHF 8.97", boxed: true},
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invoice := Invoice{TotalHTCents: "900", TotalVATCents: "100", TotalTTCCents: "1000",
				CreditAppliedCents: test.credit, AmountDueCents: test.due, TTCRoundingPolicy: "CENT",
				CashRoundingCents: "0"}
			if test.cashPolicy != "" {
				invoice.TTCRoundingPolicy, invoice.CashRoundingCents = test.cashPolicy, test.cashDelta
			}
			if lines := invoiceTotalLines(invoice); !reflect.DeepEqual(lines, test.expected) {
				t.Fatalf("lines=%#v expected=%#v", lines, test.expected)
			}
		})
	}
}

func TestInvoiceTotalLinesNeverRecalculateAmountDue(t *testing.T) {
	invoice := Invoice{TotalHTCents: "900", TotalVATCents: "100", TotalTTCCents: "1000",
		CreditAppliedCents: "103", AmountDueCents: "896", CashRoundingCents: "0", TTCRoundingPolicy: "CENT"}
	lines := invoiceTotalLines(invoice)
	if got := lines[len(lines)-1].value; got != "CHF 8.96" {
		t.Fatalf("amount due was not read authoritatively: %s", got)
	}
}

func TestInvoiceTotalsBlockHeightAccountsForOptionalLines(t *testing.T) {
	base := Invoice{TotalHTCents: "900", TotalVATCents: "100", TotalTTCCents: "1000",
		CreditAppliedCents: "0", AmountDueCents: "1000", CashRoundingCents: "0", TTCRoundingPolicy: "CENT"}
	baseHeight := invoiceTotalsBlockHeight(base)
	withCredit := base
	withCredit.CreditAppliedCents, withCredit.AmountDueCents = "103", "897"
	withRounding := base
	withRounding.TTCRoundingPolicy, withRounding.CashRoundingCents = "CASH_0_05", "2"
	withBoth := withCredit
	withBoth.TTCRoundingPolicy, withBoth.CashRoundingCents = "CASH_0_05", "2"
	if invoiceTotalsBlockHeight(withCredit) != baseHeight+48 ||
		invoiceTotalsBlockHeight(withRounding) != baseHeight+18 ||
		invoiceTotalsBlockHeight(withBoth) != baseHeight+66 {
		t.Fatalf("variable totals block heights are inconsistent")
	}
}

func TestPDFRendererRendersEveryCreditSettlementVariant(t *testing.T) {
	for _, test := range []struct {
		name, credit, due string
	}{
		{name: "without Credit Note", credit: "0", due: "7082"},
		{name: "partial", credit: "103", due: "6979"},
		{name: "fully covered", credit: "7082", due: "0"},
		{name: "large NUMERIC 21 digits", credit: "123456789012345678901", due: "876543210987654321098"},
	} {
		t.Run(test.name, func(t *testing.T) {
			invoice := rendererInvoice(1)
			invoice.CreditAppliedCents, invoice.AmountDueCents = test.credit, test.due
			data, err := NewPDFRenderer(nil).Render(context.Background(), invoice)
			if err != nil || !bytes.HasPrefix(data, []byte("%PDF")) || pdfPageCount(data) != 1 {
				t.Fatalf("invalid settlement PDF: bytes=%d pages=%d err=%v", len(data), pdfPageCount(data), err)
			}
		})
	}
}

func rendererInvoice(itemCount int) Invoice {
	name := "Client Exemple"
	invoice := Invoice{ID: "9", OrderID: "7", InvoiceNumber: "INV-20260908-A1B2C3", OrderNumber: "FS-20260907-A1B2C3",
		InvoiceDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC), CreatedAt: time.Date(2026, 9, 7, 22, 30, 0, 0, time.UTC),
		OrderStatus: "VALIDATED", DocumentPolicy: DocumentPolicyStandardV1,
		Seller: SellerSnapshot{LegalName: "FOODSHOP SARL", Address: "Rue vendeur 1", PostalCode: "1800", Locality: "Vevey",
			Country: "Suisse", Email: "info@example.invalid", Phone: "021 000 00 00"}, CustomerName: &name,
		BillingAddress: "Rue client 2", BillingPostalCode: "1000", BillingLocality: "Lausanne", BillingCountry: "Suisse",
		TotalHTCents: "6551", TotalVATCents: "531", CashRoundingCents: "0", TotalTTCCents: "7082",
		CreditAppliedCents: "0", AmountDueCents: "7082", TTCRoundingPolicy: "CENT",
		VAT: []VATSummary{{Rate: "8.10", TaxableBaseCents: "6551", VATCents: "531"}}, Locked: true}
	for index := range itemCount {
		invoice.Items = append(invoice.Items, Item{ID: fmt.Sprint(index + 1), ProductReference: fmt.Sprintf("REF-%03d", index+1),
			ProductName: fmt.Sprintf("Produit %03d", index+1), ProductUnit: "PIECE", Quantity: "2.500",
			UnitPriceCents: "450", VATRate: "8.10", TotalHTCents: "1125", TotalVATCents: "91", TotalTTCCents: "1216",
			PricingModel: "LEGACY"})
	}
	return invoice
}

func testLogo(t *testing.T, format string) []byte {
	t.Helper()
	value := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			value.Set(x, y, color.RGBA{R: 20, G: 80, B: 40, A: 255})
		}
	}
	var output bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&output, value)
	} else {
		err = jpeg.Encode(&output, value, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func pdfPageCount(data []byte) int {
	return bytes.Count(data, []byte("/Type /Page\n"))
}

func stringPointer(value string) *string { return &value }

func stringsRepeat(value string, count int) string {
	var result string
	for range count {
		result += value
	}
	return result
}
