package products_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

	validateV2Recording := &recordingProductExportDB{Pool: pool}
	validateV2Service := products.NewProductService(products.NewRepository(validateV2Recording), nil, nil)
	validateV2Handler := products.NewHandler(validateV2Service)
	v2Body := fmt.Sprintf(`{"schema_version":2,"product_count":1,"products":[{"operation":"create","import_id":"temporary-create-1","name":"Nouveau produit sec","detail":null,"unit":"KG","unit_quantity":null,"unit_content_value":"500","unit_content_unit":"G","weight_kg":"1.5","origin":"CH","tax_category_id":%q,"minimum_stock":"0","publications":[{"customer_type":"COMPANY","category_id":%q,"subcategory_id":%q,"price_cents":3500,"active":true},{"customer_type":"INDIVIDUAL","category_id":%q,"subcategory_id":%q,"price_cents":3400,"active":true}]}]}`,
		fmt.Sprint(fixture.taxCategoryID), fmt.Sprint(fixture.companyCategoryID), fmt.Sprint(fixture.companySubcategoryID), fmt.Sprint(fixture.categoryID), fmt.Sprint(fixture.subcategoryID))
	var executionsBefore int64
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM product_import_executions`).Scan(&executionsBefore); err != nil {
		t.Fatal(err)
	}
	v2Before := captureProductImportState(t, ctx, pool)
	request := httptest.NewRequest(http.MethodPost, "/admin/products/import/validate", strings.NewReader(v2Body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	validateV2Handler.ValidateImport(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"created":1`) || !strings.Contains(response.Body.String(), `"customer_types":["INDIVIDUAL","COMPANY"]`) {
		t.Fatalf("Validate V2 réel incorrect: status=%d body=%s", response.Code, response.Body.String())
	}
	v2After := captureProductImportState(t, ctx, pool)
	if v2Before != v2After {
		t.Fatalf("Validate V2 a muté PostgreSQL: before=%+v after=%+v", v2Before, v2After)
	}
	var executionsAfter int64
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM product_import_executions`).Scan(&executionsAfter); err != nil || executionsAfter != executionsBefore {
		t.Fatalf("Validate V2 a écrit l'idempotence: before=%d after=%d err=%v", executionsBefore, executionsAfter, err)
	}
	assertReadOnlyRepeatableRead(t, validateV2Recording.options)
	if validateV2Recording.queries != 5 {
		t.Fatalf("Validate V2 doit conserver cinq lectures bulk, obtenu %d", validateV2Recording.queries)
	}

	request = httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(v2Body))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	validateV2Handler.Import(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"missing_idempotency_key"`) || len(validateV2Recording.options) != 1 {
		t.Fatalf("PUT V2 sans clé non bloqué avant repository: status=%d tx=%d body=%s", response.Code, len(validateV2Recording.options), response.Body.String())
	}
	if afterPut := captureProductImportState(t, ctx, pool); afterPut != v2Before {
		t.Fatalf("PUT V2 a muté PostgreSQL: before=%+v after=%+v", v2Before, afterPut)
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
