package main

import (
	"context"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func TestSeedCatalogPostgreSQLIsIdempotent(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement configuration test impossible")
	}
	cfg := config.Load()
	cfg.DBName = testdb.Create(t, "seedcatalog", "../../migrations").Name
	conn, err := database.Connect(cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())

	if err := seedCatalog(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	first := seedCounts(t, tx)
	var stockProductID int64
	if err := tx.QueryRow(context.Background(), `SELECT s.product_id
FROM stocks s JOIN products p ON p.id=s.product_id
WHERE p.reference LIKE 'DEV-CAT-%' ORDER BY p.reference LIMIT 1`).Scan(&stockProductID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `UPDATE stocks SET quantity=987.000 WHERE product_id=$1`, stockProductID); err != nil {
		t.Fatal(err)
	}
	var promotionProductID int64
	if err := tx.QueryRow(context.Background(), `SELECT pp.product_id
FROM product_promotions pp JOIN products p ON p.id=pp.product_id
WHERE p.reference LIKE 'DEV-CAT-%' ORDER BY p.reference LIMIT 1`).Scan(&promotionProductID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `UPDATE product_promotions SET promotional_price_cents=1,active=FALSE WHERE product_id=$1`, promotionProductID); err != nil {
		t.Fatal(err)
	}
	if err := seedCatalog(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	second := seedCounts(t, tx)
	var preservedStock string
	if err := tx.QueryRow(context.Background(), `SELECT quantity::text FROM stocks WHERE product_id=$1`, stockProductID).Scan(&preservedStock); err != nil {
		t.Fatal(err)
	}
	if preservedStock != "987.000" {
		t.Fatalf("existing stock overwritten: %s", preservedStock)
	}
	var preservedPrice int32
	var preservedActive bool
	if err := tx.QueryRow(context.Background(), `SELECT promotional_price_cents,active FROM product_promotions WHERE product_id=$1`, promotionProductID).Scan(&preservedPrice, &preservedActive); err != nil {
		t.Fatal(err)
	}
	if preservedPrice != 1 || preservedActive {
		t.Fatalf("existing promotion overwritten: price=%d active=%t", preservedPrice, preservedActive)
	}
	if first != second || first.products != len(developmentProducts) || first.categories != 5 ||
		first.companyCategories != 5 || first.subcategories != 7 || first.companySubcategories != 7 ||
		first.individualPublications != len(developmentProducts) || first.companyPublications != len(developmentProducts) {
		t.Fatalf("counts first=%+v second=%+v", first, second)
	}
}

type catalogSeedCounts struct {
	products, categories, companyCategories, subcategories, companySubcategories int
	stocks, promotions, individualPublications, companyPublications              int
}

func seedCounts(t *testing.T, tx pgx.Tx) catalogSeedCounts {
	t.Helper()
	var counts catalogSeedCounts
	queries := []struct {
		query string
		value *int
	}{
		{`SELECT COUNT(*) FROM products WHERE reference LIKE 'DEV-CAT-%'`, &counts.products},
		{`SELECT COUNT(*) FROM categories WHERE customer_type='INDIVIDUAL' AND name LIKE 'DEV — %' AND name <> 'DEV — Catalogue TVA 8.10'`, &counts.categories},
		{`SELECT COUNT(*) FROM categories WHERE customer_type='COMPANY' AND name LIKE 'DEV — %' AND name <> 'DEV — Catalogue TVA 8.10'`, &counts.companyCategories},
		{`SELECT COUNT(*) FROM subcategories WHERE customer_type='INDIVIDUAL' AND name LIKE 'DEV — %'`, &counts.subcategories},
		{`SELECT COUNT(*) FROM subcategories WHERE customer_type='COMPANY' AND name LIKE 'DEV — %'`, &counts.companySubcategories},
		{`SELECT COUNT(*) FROM stocks s JOIN products p ON p.id=s.product_id WHERE p.reference LIKE 'DEV-CAT-%'`, &counts.stocks},
		{`SELECT COUNT(*) FROM product_promotions pp JOIN products p ON p.id=pp.product_id WHERE p.reference LIKE 'DEV-CAT-%'`, &counts.promotions},
		{`SELECT COUNT(*) FROM catalog_product_publications publication JOIN products product ON product.id=publication.product_id WHERE publication.customer_type='INDIVIDUAL' AND product.reference LIKE 'DEV-CAT-%'`, &counts.individualPublications},
		{`SELECT COUNT(*) FROM catalog_product_publications publication JOIN products product ON product.id=publication.product_id WHERE publication.customer_type='COMPANY' AND product.reference LIKE 'DEV-CAT-%'`, &counts.companyPublications},
	}
	for _, item := range queries {
		if err := tx.QueryRow(context.Background(), item.query).Scan(item.value); err != nil {
			t.Fatal(err)
		}
	}
	return counts
}
