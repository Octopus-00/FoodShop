package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
	"time"

	"foodshop/api/internal/storage"
)

type rendererLogoStore struct{ data []byte }

func (store rendererLogoStore) Open(context.Context, string) (storage.OpenedImage, error) {
	return storage.OpenedImage{Content: &rendererReadSeekCloser{Reader: bytes.NewReader(store.data)}, Size: int64(len(store.data))}, nil
}

type rendererReadSeekCloser struct{ *bytes.Reader }

func (*rendererReadSeekCloser) Close() error { return nil }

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
	for input, expected := range map[string]string{"0": "CHF 0.00", "1": "CHF 0.01", "450": "CHF 4.50", "6551": "CHF 65.51"} {
		if got := formatMoney(input); got != expected {
			t.Fatalf("money %s = %s", input, got)
		}
	}
	for input, expected := range map[string]string{"8.10": "8.10 %", "2.60": "2.60 %"} {
		if got := formatVAT(input); got != expected {
			t.Fatalf("VAT %s = %s", input, got)
		}
	}
}

func rendererInvoice(itemCount int) Invoice {
	name := "Client Exemple"
	invoice := Invoice{ID: "9", OrderID: "7", InvoiceNumber: "INV-20260908-A1B2C3", OrderNumber: "FS-20260907-A1B2C3",
		InvoiceDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC), CreatedAt: time.Date(2026, 9, 7, 22, 30, 0, 0, time.UTC),
		Seller: SellerSnapshot{LegalName: "FOODSHOP SARL", Address: "Rue vendeur 1", PostalCode: "1800", Locality: "Vevey",
			Country: "Suisse", Email: "info@example.invalid", Phone: "021 000 00 00"}, CustomerName: &name,
		BillingAddress: "Rue client 2", BillingPostalCode: "1000", BillingLocality: "Lausanne", BillingCountry: "Suisse",
		TotalHTCents: "6551", TotalVATCents: "531", TotalTTCCents: "7082",
		VAT: []VATSummary{{Rate: "8.10", TaxableBaseCents: "6551", VATCents: "531"}}, Locked: true}
	for index := range itemCount {
		invoice.Items = append(invoice.Items, Item{ID: fmt.Sprint(index + 1), ProductReference: fmt.Sprintf("REF-%03d", index+1),
			ProductName: fmt.Sprintf("Produit %03d", index+1), ProductUnit: "PIECE", Quantity: "2.500",
			UnitPriceCents: "450", VATRate: "8.10", TotalHTCents: "1125", TotalVATCents: "91", TotalTTCCents: "1216"})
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
