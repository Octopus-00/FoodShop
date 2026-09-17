package orders

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestCheckoutPackageV2PostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	userID := fixture.createUser(t, "package-v2", "INDIVIDUAL", "USER")
	if _, err := fixture.pool.Exec(ctx, `UPDATE users
		SET customer_number=$2,address='Street 1',postal_code='1000',locality='Lausanne',country='CH'
		WHERE id=$1`, userID, fmt.Sprintf("QV2-%d", stamp)); err != nil {
		t.Fatal(err)
	}
	var categoryID, subcategoryID, taxID, productID int64
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO categories(name) VALUES($1) RETURNING id`,
		fmt.Sprintf("Quantity V2 %d", stamp)).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name) VALUES($1,$2) RETURNING id`,
		categoryID, fmt.Sprintf("Quantity V2 %d", stamp)).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`,
		fmt.Sprintf("Quantity V2 %d", stamp)).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO products
		(reference,name,category_id,subcategory_id,price_cents,unit,weight_kg,tax_category_id,minimum_stock,active)
		VALUES($1,'Ail AGLIONE x7',$2,$3,3500,'KG',1.500,$4,0,TRUE) RETURNING id`,
		fmt.Sprintf("QV2-%d", stamp), categoryID, subcategoryID, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `UPDATE catalog_product_publications
		SET category_id=$2,subcategory_id=$3,price_cents=3500,active=TRUE
		WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, productID, categoryID, subcategoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,2.000)`, productID); err != nil {
		t.Fatal(err)
	}

	logicalNow := time.Date(2026, 9, 17, 10, 0, 0, 0, mustZurichLocation())
	service := NewCheckoutServiceWithClock(NewTransactor(fixture.pool), &integrationCheckoutNumbers{}, func() time.Time { return logicalNow })
	detail, err := service.Checkout(ctx, CheckoutIdentity{UserID: userID, Role: "USER", CustomerType: "INDIVIDUAL"}, CheckoutRequest{
		IdempotencyKey: fmt.Sprintf("quantity-v2-%d", stamp),
		Items:          []CheckoutItemRequest{{ProductID: productID, Quantity: "2"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Items) != 1 || detail.Items[0].PricingModel != LinePricingModelPackageV2 ||
		detail.Items[0].PackageWeightKG == nil || *detail.Items[0].PackageWeightKG != "1.500" ||
		detail.Items[0].LineHTExact.PostgreSQLString() != "10500.000" {
		t.Fatalf("Checkout PACKAGE_V2=%+v", detail.Items)
	}

	if _, err := fixture.pool.Exec(ctx, `UPDATE products SET weight_kg=1.700 WHERE id=$1`, productID); err != nil {
		t.Fatal(err)
	}
	var model, weight, exact string
	if err := fixture.pool.QueryRow(ctx, `SELECT pricing_model::text,package_weight_kg::text,line_ht_exact_cents::text
		FROM order_items WHERE order_id=$1`, detail.Order.ID).Scan(&model, &weight, &exact); err != nil {
		t.Fatal(err)
	}
	if model != "PACKAGE_V2" || weight != "1.500" || exact != "10500.000" {
		t.Fatalf("snapshot after Product mutation=%s/%s/%s", model, weight, exact)
	}
	if _, err := fixture.pool.Exec(ctx, `UPDATE products SET weight_kg=1.500 WHERE id=$1`, productID); err != nil {
		t.Fatal(err)
	}

	if err := NewAdminOrderValidationService(NewTransactor(fixture.pool), testInvoiceIssuer(t)).ValidateOrder(ctx, fixture.adminID, detail.Order.ID); err != nil {
		t.Fatal(err)
	}
	var stock, sale, invoiceModel, invoiceWeight, invoiceExact string
	if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, productID).Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stock_movements WHERE order_item_id=$1 AND movement_type='SALE'`, detail.Items[0].ID).Scan(&sale); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `SELECT item.pricing_model::text,item.package_weight_kg::text,item.line_ht_exact_cents::text
		FROM invoice_items item JOIN invoices invoice ON invoice.id=item.invoice_id WHERE invoice.order_id=$1`, detail.Order.ID).
		Scan(&invoiceModel, &invoiceWeight, &invoiceExact); err != nil {
		t.Fatal(err)
	}
	if stock != "0.000" || sale != "2.000" || invoiceModel != "PACKAGE_V2" || invoiceWeight != "1.500" || invoiceExact != "10500.000" {
		t.Fatalf("validation stock/sale/invoice=%s/%s/%s/%s/%s", stock, sale, invoiceModel, invoiceWeight, invoiceExact)
	}
}
