package main

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/catalog"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"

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
	units := make(map[string]int)
	weights := make(map[string]bool)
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
		units[product.unit]++
		_, _, _, weight := volumeMetadata(product.unit, product.reference)
		if product.unit == "KG" {
			if weight == nil {
				t.Fatalf("KG without package weight: %+v", product)
			}
			weights[weight.(string)] = true
		}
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
	if !reflect.DeepEqual(units, map[string]int{"KG": 300, "PIECE": 300, "BOUTEILLE": 300, "COLIS": 300}) {
		t.Fatalf("unexpected modern unit distribution: %#v", units)
	}
	if !reflect.DeepEqual(weights, map[string]bool{"0.500": true, "0.750": true, "1.000": true, "1.500": true, "2.000": true}) {
		t.Fatalf("unexpected KG package weights: %#v", weights)
	}
	reference := makeVolumeProduct(1)
	_, _, _, weight := volumeMetadata(reference.unit, reference.reference)
	if reference.unit != "KG" || reference.price != 3500 || weight != "1.500" {
		t.Fatalf("invalid PACKAGE_V2 reference product: product=%+v weight=%v", reference, weight)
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
	cfg.DBName = testdb.Create(t, "seedvolume", "../../migrations").Name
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
	var stockProductID int64
	if err := tx.QueryRow(context.Background(), `SELECT s.product_id
FROM stocks s JOIN products p ON p.id=s.product_id
WHERE p.reference LIKE 'DEV-VOL-%' ORDER BY p.reference LIMIT 1`).Scan(&stockProductID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `UPDATE stocks SET quantity=987.000 WHERE product_id=$1`, stockProductID); err != nil {
		t.Fatal(err)
	}
	var promotionProductID int64
	if err := tx.QueryRow(context.Background(), `SELECT pp.product_id
FROM product_promotions pp JOIN products p ON p.id=pp.product_id
WHERE p.reference LIKE 'DEV-VOL-%' ORDER BY p.reference LIMIT 1`).Scan(&promotionProductID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `UPDATE product_promotions SET promotional_price_cents=1,active=FALSE WHERE product_id=$1`, promotionProductID); err != nil {
		t.Fatal(err)
	}
	if err := seedCatalogVolume(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	second := testVolumeCounts(t, tx)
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
	expected := volumeCounts{products: 1200, categories: 10, subcategories: 40, stocks: 1080, promotions: 120}
	if first != second || first.products != expected.products || first.categories != expected.categories || first.subcategories != expected.subcategories {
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
	cfg.DBName = testdb.Create(t, "seedvolume", "../../migrations").Name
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
	repository := catalog.NewRepository(tx)
	page, err := repository.ListProducts(context.Background(), catalogaudience.Individual, catalog.ProductFilter{Page: 1, Limit: 40})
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
