package main

import (
	"context"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"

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
	if cfg.DBName != "foodshop" {
		t.Fatalf("base interdite: %q", cfg.DBName)
	}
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
	if err := seedCatalog(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	second := seedCounts(t, tx)
	if first != second || first.products != len(developmentProducts) || first.categories != 5 || first.promotions != 3 || first.stocks != 11 {
		t.Fatalf("counts first=%+v second=%+v", first, second)
	}
}

type catalogSeedCounts struct {
	products, categories, subcategories, stocks, promotions int
}

func seedCounts(t *testing.T, tx pgx.Tx) catalogSeedCounts {
	t.Helper()
	var counts catalogSeedCounts
	queries := []struct {
		query string
		value *int
	}{
		{`SELECT COUNT(*) FROM products WHERE reference LIKE 'DEV-CAT-%'`, &counts.products},
		{`SELECT COUNT(*) FROM categories WHERE name LIKE 'DEV — %' AND name <> 'DEV — Catalogue TVA 8.10'`, &counts.categories},
		{`SELECT COUNT(*) FROM subcategories WHERE name LIKE 'DEV — %'`, &counts.subcategories},
		{`SELECT COUNT(*) FROM stocks s JOIN products p ON p.id=s.product_id WHERE p.reference LIKE 'DEV-CAT-%'`, &counts.stocks},
		{`SELECT COUNT(*) FROM product_promotions pp JOIN products p ON p.id=pp.product_id WHERE p.reference LIKE 'DEV-CAT-%'`, &counts.promotions},
	}
	for _, item := range queries {
		if err := tx.QueryRow(context.Background(), item.query).Scan(item.value); err != nil {
			t.Fatal(err)
		}
	}
	return counts
}
