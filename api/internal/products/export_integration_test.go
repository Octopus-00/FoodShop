package products_test

import (
	"context"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/products"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type recordingProductExportDB struct {
	*pgxpool.Pool
	options []pgx.TxOptions
	queries int
}

func (db *recordingProductExportDB) BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error) {
	db.options = append(db.options, options)
	tx, err := db.Pool.BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	return &recordingProductTransaction{Tx: tx, queries: &db.queries}, nil
}

type recordingProductTransaction struct {
	pgx.Tx
	queries *int
}

func (tx *recordingProductTransaction) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	(*tx.queries)++
	return tx.Tx.Query(ctx, sql, args...)
}

func TestProductExportRepositorySnapshot(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "productexport", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL temporaire impossible")
	}
	t.Cleanup(pool.Close)
	fixture := createFixtureParents(t, ctx, pool)

	legacyParams := fixture.params("EXPORT-G", "Legacy G", "0", true)
	legacyParams.Unit = "G"
	legacyParams.UnitQuantity = stringPointer("250.000")
	legacyParams.UnitContentValue = stringPointer("500.000")
	legacyParams.UnitContentUnit = stringPointer("G")
	legacyParams.MinimumStock = "2.500"
	legacy, err := products.NewRepository(pool).CreateAdmin(ctx, legacyParams)
	if err != nil {
		t.Fatalf("création legacy: %v", err)
	}
	kgParams := fixture.params("EXPORT-KG", "Package KG", "0", true)
	kgParams.Unit = "KG"
	kgParams.WeightKg = stringPointer("1.500")
	kg, err := products.NewRepository(pool).CreateAdmin(ctx, kgParams)
	if err != nil {
		t.Fatalf("création KG: %v", err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM catalog_product_publications WHERE product_id=$1`, kg.ID); err != nil {
		t.Fatalf("préparation produit sans publication: %v", err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO catalog_product_publications
        (product_id,customer_type,category_id,subcategory_id,price_cents,active)
		VALUES ($1,'COMPANY',$2,$3,3300,FALSE)`,
		legacy.ID, fixture.companyCategoryID, fixture.companySubcategoryID); err != nil {
		t.Fatalf("publications export: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE products SET image_path='products/export/secret.png' WHERE id=$1`, legacy.ID); err != nil {
		t.Fatalf("image fixture: %v", err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,42.000)`, legacy.ID); err != nil {
		t.Fatalf("stock fixture: %v", err)
	}

	before := tableCounts(t, ctx, pool)
	recording := &recordingProductExportDB{Pool: pool}
	exported, err := products.NewRepository(recording).ExportProducts(ctx)
	if err != nil {
		t.Fatalf("ExportProducts: %v", err)
	}
	after := tableCounts(t, ctx, pool)
	if before != after {
		t.Fatalf("l'export a muté la base: before=%v after=%v", before, after)
	}
	if len(recording.options) != 1 || recording.options[0].IsoLevel != pgx.RepeatableRead || recording.options[0].AccessMode != pgx.ReadOnly {
		t.Fatalf("transaction snapshot incorrecte: %#v", recording.options)
	}
	for i := 1; i < len(exported); i++ {
		if exported[i-1].ID >= exported[i].ID {
			t.Fatalf("ordre Product non déterministe: %d puis %d", exported[i-1].ID, exported[i].ID)
		}
	}
	legacyExport := findExportProduct(t, exported, legacy.ID)
	if legacyExport.Unit != "G" || value(legacyExport.UnitQuantity) != "250" || value(legacyExport.UnitContentValue) != "500" ||
		value(legacyExport.UnitContentUnit) != "G" || legacyExport.MinimumStock != "2.5" {
		t.Fatalf("décimaux/legacy non canoniques: %+v", legacyExport)
	}
	if len(legacyExport.Publications) != 2 || legacyExport.Publications[0].Audience != "INDIVIDUAL" || legacyExport.Publications[1].Audience != "COMPANY" {
		t.Fatalf("ordre publications incorrect: %+v", legacyExport.Publications)
	}
	kgExport := findExportProduct(t, exported, kg.ID)
	if kgExport.Unit != "KG" || value(kgExport.WeightKg) != "1.5" || kgExport.Publications == nil || len(kgExport.Publications) != 0 {
		t.Fatalf("KG/publications vides incorrects: %+v", kgExport)
	}
}

type exportTableCounts struct {
	products, publications, stocks, movements, promotions int64
}

func tableCounts(t *testing.T, ctx context.Context, pool *pgxpool.Pool) exportTableCounts {
	t.Helper()
	var result exportTableCounts
	if err := pool.QueryRow(ctx, `SELECT
        (SELECT COUNT(*) FROM products),
        (SELECT COUNT(*) FROM catalog_product_publications),
        (SELECT COUNT(*) FROM stocks),
        (SELECT COUNT(*) FROM stock_movements),
        (SELECT COUNT(*) FROM product_promotions)`).Scan(
		&result.products, &result.publications, &result.stocks, &result.movements, &result.promotions); err != nil {
		t.Fatalf("comptage tables export: %v", err)
	}
	return result
}

func findExportProduct(t *testing.T, exported []products.ExportProduct, id int64) products.ExportProduct {
	t.Helper()
	for _, product := range exported {
		if product.ID == id {
			return product
		}
	}
	t.Fatalf("produit exporté %d absent", id)
	return products.ExportProduct{}
}

func stringPointer(value string) *string { return &value }

func value(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}
