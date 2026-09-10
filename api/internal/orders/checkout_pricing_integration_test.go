package orders

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPriceCheckoutPostgreSQL(t *testing.T) {
	fixture := newCatalogIntegrationFixture(t)
	ctx := context.Background()
	company := companyCustomer()

	price := func(productID int64, quantity string) (PricedCheckout, error) {
		request := ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{ProductID: productID, Quantity: mustPricingQuantity(t, quantity)}}}
		var priced PricedCheckout
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			priced, err = PriceCheckout(ctx, store, request, company, time.Now())
			return err
		})
		return priced, err
	}

	var stockBefore string
	if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productID).Scan(&stockBefore); err != nil {
		t.Fatal(err)
	}
	var salesBefore int
	if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE product_id=$1 AND movement_type='SALE'`, fixture.productID).Scan(&salesBefore); err != nil {
		t.Fatal(err)
	}

	valid, err := price(fixture.productID, "5.000")
	if err != nil || len(valid.Items) != 1 || valid.Items[0].UnitPrice != 900 || valid.Items[0].LineTotal.PostgreSQLString() != "4500" {
		t.Fatalf("Product actif/promotion/stock exact incorrects: %+v err=%v", valid, err)
	}
	if _, err := price(fixture.inactiveProductID, "1.000"); !errors.Is(err, ErrProductInactive) {
		t.Fatalf("Product inactif accepté: %v", err)
	}
	inactiveTax, err := price(fixture.inactiveTaxProduct, "1.000")
	if err != nil || inactiveTax.Items[0].VATRate.PostgreSQLString() != "2.60" {
		t.Fatalf("Tax Category inactive bloquante ou mal snapshotée: %+v err=%v", inactiveTax, err)
	}
	if _, err := price(fixture.zeroStockProduct, "1.000"); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("Stock zéro accepté: %v", err)
	}
	if _, err := price(fixture.productID, "5.001"); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("Stock insuffisant accepté: %v", err)
	}
	if _, err := price(fixture.missingStockProduct, "1.000"); !errors.Is(err, ErrStockNotFound) {
		t.Fatalf("Stock absent mal propagé: %v", err)
	}

	var stockAfter string
	if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productID).Scan(&stockAfter); err != nil {
		t.Fatal(err)
	}
	var salesAfter int
	if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE product_id=$1 AND movement_type='SALE'`, fixture.productID).Scan(&salesAfter); err != nil {
		t.Fatal(err)
	}
	if stockAfter != stockBefore || salesAfter != salesBefore {
		t.Fatalf("pricing a modifié Stock/SALE: stock %s→%s sales %d→%d", stockBefore, stockAfter, salesBefore, salesAfter)
	}
}

func TestPriceCheckoutHoldsProductPromotionAndStockLocks(t *testing.T) {
	fixture := newCatalogIntegrationFixture(t)
	ctx := context.Background()
	quantity := mustPricingQuantity(t, "1.000")
	lockCheckout := func(store *TransactionStore) error {
		_, err := PriceCheckout(ctx, store, ParsedCheckoutRequest{Items: []ParsedCheckoutItem{{
			ProductID: fixture.productID,
			Quantity:  quantity,
		}}}, companyCustomer(), time.Now())
		return err
	}

	t.Run("product", func(t *testing.T) {
		assertCatalogUpdateWaits(t, fixture.pool, lockCheckout,
			`UPDATE products SET name='Produit concurrent 47E-5' WHERE id=$1`, fixture.productID)
	})
	t.Run("promotion", func(t *testing.T) {
		assertCatalogUpdateWaits(t, fixture.pool, lockCheckout,
			`UPDATE catalog_product_promotions AS promotion SET active=FALSE
             FROM catalog_product_publications AS publication
             WHERE promotion.publication_id=publication.id AND publication.product_id=$1 AND publication.customer_type='COMPANY'`, fixture.productID)
		mustCustomerExec(t, fixture.pool, `UPDATE catalog_product_promotions AS promotion SET active=TRUE
            FROM catalog_product_publications AS publication
            WHERE promotion.publication_id=publication.id AND publication.product_id=$1 AND publication.customer_type='COMPANY'`, fixture.productID)
	})
	t.Run("stock", func(t *testing.T) {
		assertCatalogUpdateWaits(t, fixture.pool, lockCheckout,
			`UPDATE stocks SET quantity=4.000 WHERE product_id=$1`, fixture.productID)
	})
}
