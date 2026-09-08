package orders

import (
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/invoices"
	"foodshop/api/internal/storage"
)

func testInvoiceLogoStore(t *testing.T) invoices.LogoStore {
	t.Helper()
	store, err := storage.NewLocalImageStore(config.Load().StorageRoot)
	if err != nil {
		t.Fatalf("invoice test logo store: %v", err)
	}
	return store
}

func testInvoiceIssuer(t *testing.T) *invoices.Issuer {
	t.Helper()
	return invoices.NewIssuer(invoices.NewNumberGenerator(), testInvoiceLogoStore(t))
}
