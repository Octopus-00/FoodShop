package products_test

import (
	"context"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/products"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestProductImportValidateRealExportRoundTripIsReadOnly(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "importvalidate", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL temporaire impossible")
	}
	t.Cleanup(pool.Close)

	fixture := createFixtureParents(t, ctx, pool)
	repository := products.NewRepository(pool)
	first, err := repository.CreateAdmin(ctx, fixture.params("IMPORT-PIECE", "Import Piece", "0", true))
	if err != nil {
		t.Fatalf("création produit PIECE: %v", err)
	}
	secondParams := fixture.params("IMPORT-KG", "Import KG", "0", false)
	secondParams.Unit = "KG"
	secondParams.WeightKg = stringPointer("1.500")
	second, err := repository.CreateAdmin(ctx, secondParams)
	if err != nil {
		t.Fatalf("création produit KG: %v", err)
	}
	if first.ID == second.ID {
		t.Fatal("fixtures produits non distinctes")
	}

	exportRecording := &recordingProductExportDB{Pool: pool}
	exported, err := products.NewRepository(exportRecording).ExportProducts(ctx)
	if err != nil {
		t.Fatalf("ExportProducts: %v", err)
	}
	assertReadOnlyRepeatableRead(t, exportRecording.options)
	document := importDocumentFromExport(exported)
	before := captureProductImportState(t, ctx, pool)

	validateRecording := &recordingProductExportDB{Pool: pool}
	service := products.NewProductService(products.NewRepository(validateRecording), nil, nil)
	plan, err := service.ValidateProductImport(ctx, document)
	if err != nil {
		t.Fatalf("ValidateProductImport: %v", err)
	}
	after := captureProductImportState(t, ctx, pool)
	if before != after {
		t.Fatalf("validate a muté PostgreSQL: before=%+v after=%+v", before, after)
	}
	assertReadOnlyRepeatableRead(t, validateRecording.options)
	if !plan.Valid || plan.Summary.Total != len(exported) || plan.Summary.Updated != 0 || plan.Summary.Unchanged != len(exported) ||
		len(plan.Changes) != 0 || len(plan.Errors) != 0 || plan.ErrorsTruncated {
		t.Fatalf("round-trip export/validate incorrect: %+v", plan)
	}
}

func importDocumentFromExport(exported []products.ExportProduct) products.ProductImportDocument {
	document := products.ProductImportDocument{
		SchemaVersion: 1,
		ExportedAt:    time.Now().UTC(),
		ProductCount:  len(exported),
		Products:      make([]products.ProductImportProduct, len(exported)),
	}
	for index, product := range exported {
		item := products.ProductImportProduct{
			ID: product.ID, Reference: product.Reference, ExpectedUpdatedAt: product.ExpectedUpdatedAt,
			Name: product.Name, Detail: product.Detail, Unit: product.Unit,
			UnitQuantity: product.UnitQuantity, UnitContentValue: product.UnitContentValue,
			UnitContentUnit: product.UnitContentUnit, WeightKg: product.WeightKg, Origin: product.Origin,
			TaxCategoryID: product.TaxCategoryID, MinimumStock: product.MinimumStock,
			Publications: make([]products.ProductImportPublication, len(product.Publications)),
		}
		for publicationIndex, publication := range product.Publications {
			item.Publications[publicationIndex] = products.ProductImportPublication{
				Audience: publication.Audience, CategoryID: publication.CategoryID,
				SubcategoryID: publication.SubcategoryID, PriceCents: publication.PriceCents,
				Active: publication.Active,
			}
		}
		document.Products[index] = item
	}
	return document
}

func assertReadOnlyRepeatableRead(t *testing.T, options []pgx.TxOptions) {
	t.Helper()
	if len(options) != 1 || options[0].IsoLevel != pgx.RepeatableRead || options[0].AccessMode != pgx.ReadOnly {
		t.Fatalf("transaction attendue REPEATABLE READ READ ONLY: %#v", options)
	}
}

type productImportDatabaseState struct {
	Products, Publications, Stocks, LegacyPromotions, CatalogPromotions int64
	ProductVersions, StockValues, Images                                string
	LegacyPromotionValues, CatalogPromotionValues                       string
}

func captureProductImportState(t *testing.T, ctx context.Context, pool *pgxpool.Pool) productImportDatabaseState {
	t.Helper()
	var state productImportDatabaseState
	err := pool.QueryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM products),
		(SELECT COUNT(*) FROM catalog_product_publications),
		(SELECT COUNT(*) FROM stocks),
		(SELECT COUNT(*) FROM product_promotions),
		(SELECT COUNT(*) FROM catalog_product_promotions),
		(SELECT COALESCE(md5(string_agg(id::text || ':' || updated_at::text, ',' ORDER BY id)), '') FROM products),
		(SELECT COALESCE(md5(string_agg(product_id::text || ':' || quantity::text, ',' ORDER BY product_id)), '') FROM stocks),
		(SELECT COALESCE(md5(string_agg(id::text || ':' || COALESCE(image_path, ''), ',' ORDER BY id)), '') FROM products),
		(SELECT COALESCE(md5(string_agg(id::text || ':' || promotional_price_cents::text || ':' || active::text, ',' ORDER BY id)), '') FROM product_promotions),
		(SELECT COALESCE(md5(string_agg(id::text || ':' || promotional_price_cents::text || ':' || active::text, ',' ORDER BY id)), '') FROM catalog_product_promotions)`).Scan(
		&state.Products, &state.Publications, &state.Stocks, &state.LegacyPromotions,
		&state.CatalogPromotions, &state.ProductVersions, &state.StockValues, &state.Images,
		&state.LegacyPromotionValues, &state.CatalogPromotionValues)
	if err != nil {
		t.Fatalf("capture état import: %v", err)
	}
	return state
}
