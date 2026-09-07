package main

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/catalog"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func TestValidateOptIn(t *testing.T) {
	for _, test := range []struct {
		value    string
		accepted bool
	}{{"", false}, {"true", false}, {"0", false}, {"1", true}} {
		err := validateOptIn(test.value)
		if (err == nil) != test.accepted {
			t.Fatalf("value=%q error=%v", test.value, err)
		}
		if err != nil && !strings.Contains(err.Error(), allowSeedEnvironment) {
			t.Fatalf("erreur sans instruction d'opt-in: %v", err)
		}
	}
}

func TestVolumeDatasetIsDeterministicAndIsolated(t *testing.T) {
	seen := make(map[string]bool, volumeProductCount)
	counts := volumeCounts{}
	for index := 1; index <= volumeProductCount; index++ {
		product := makeVolumeProduct(index)
		if !strings.HasPrefix(product.reference, volumeReferencePrefix) || seen[product.reference] || product.price <= 0 {
			t.Fatalf("invalid product spec: %+v", product)
		}
		if !reflect.DeepEqual(product, makeVolumeProduct(index)) {
			t.Fatalf("product %d is not deterministic", index)
		}
		seen[product.reference] = true
		if product.stock >= 0 {
			counts.stocks++
		}
		if product.promotionalPrice != nil {
			counts.promotions++
			if *product.promotionalPrice <= 0 || *product.promotionalPrice >= product.price {
				t.Fatalf("invalid promotion: %+v", product)
			}
		}
	}
	if len(seen) != 1200 || counts.stocks != 1080 || counts.promotions != 120 {
		t.Fatalf("products=%d stocks=%d promotions=%d", len(seen), counts.stocks, counts.promotions)
	}
}

func TestSeedCatalogVolumePostgreSQLIsIdempotent(t *testing.T) {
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

	if err := seedCatalogVolume(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	first := testVolumeCounts(t, tx)
	if err := seedCatalogVolume(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	second := testVolumeCounts(t, tx)
	expected := volumeCounts{products: 1200, categories: 10, subcategories: 40, stocks: 1080, promotions: 120}
	if first != expected || second != expected {
		t.Fatalf("counts first=%+v second=%+v expected=%+v", first, second, expected)
	}

	if _, err := tx.Exec(context.Background(), `UPDATE products SET name='incompatible' WHERE reference='DEV-VOL-000001'`); err != nil {
		t.Fatal(err)
	}
	if err := seedCatalogVolume(context.Background(), tx); err == nil {
		t.Fatal("incompatible volume product was silently accepted")
	}
}

func TestVolumeCatalogRepositoryPagination(t *testing.T) {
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

	repository := catalog.NewRepository(conn)
	page, err := repository.ListProducts(context.Background(), catalog.ProductFilter{Page: 1, Limit: 40})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 40 || page.Total < volumeProductCount {
		t.Fatalf("items=%d total=%d", len(page.Items), page.Total)
	}
}

func testVolumeCounts(t *testing.T, tx pgx.Tx) volumeCounts {
	t.Helper()
	counts, err := readVolumeCounts(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	return counts
}
