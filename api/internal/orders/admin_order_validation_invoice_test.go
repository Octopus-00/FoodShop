package orders

import "foodshop/api/internal/invoices"

func testInvoiceIssuer() *invoices.Issuer {
	// Les fixtures existantes n'installent aucun logo vendeur ; nil reste donc
	// volontairement suffisant pour vérifier l'émission structurée.
	return invoices.NewIssuer(invoices.NewNumberGenerator(), nil)
}
