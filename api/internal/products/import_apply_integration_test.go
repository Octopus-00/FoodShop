package products_test

import (
	"context"
	"math/big"
	"os"
	"sync"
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

func TestProductImportApplyTransactionalIdempotentAndConcurrent(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "productimport", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL temporaire impossible")
	}
	t.Cleanup(pool.Close)

	fixture := createFixtureParents(t, ctx, pool)
	repository := products.NewRepository(pool)
	first, err := repository.CreateAdmin(ctx, fixture.params("IMPORT-APPLY-A", "Import A", "7", true))
	if err != nil {
		t.Fatalf("création produit A: %v", err)
	}
	second, err := repository.CreateAdmin(ctx, fixture.params("IMPORT-APPLY-B", "Import B", "11", true))
	if err != nil {
		t.Fatalf("création produit B: %v", err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO catalog_product_publications
        (product_id,customer_type,category_id,subcategory_id,price_cents,active)
        VALUES($1,'COMPANY',$2,$3,650,TRUE)`, first.ID, fixture.companyCategoryID, fixture.companySubcategoryID); err != nil {
		t.Fatalf("publication Company: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE products SET image_path='products/import/apply-a.png' WHERE id=$1`, first.ID); err != nil {
		t.Fatalf("image fixture: %v", err)
	}

	mutationRecording := &recordingProductExportDB{Pool: pool}
	service := products.NewProductService(products.NewRepository(mutationRecording), nil, nil)
	empty := products.ProductImportDocument{SchemaVersion: 1, ExportedAt: time.Now().UTC(), Products: []products.ProductImportProduct{}}
	if plan, applyErr := service.ImportProducts(ctx, empty); applyErr != nil || !plan.Valid || plan.Summary.Total != 0 {
		t.Fatalf("import vide non no-op: plan=%+v err=%v", plan, applyErr)
	}

	exported := exportForImportTest(t, ctx, repository)
	document := importDocumentFromExport(exported)
	firstIndex, secondIndex := importProductIndexes(t, document, first.ID, second.ID)
	document.Products[firstIndex].Name = "Import A modifié"
	for index := range document.Products[firstIndex].Publications {
		document.Products[firstIndex].Publications[index].PriceCents += 25
		document.Products[firstIndex].Publications[index].Active = false
	}
	document.Products[secondIndex].Name = "Import B modifié"

	before := captureProductImportState(t, ctx, pool)
	secondPublicationBefore := productPublicationVersion(t, ctx, pool, second.ID, "INDIVIDUAL")
	plan, err := service.ImportProducts(ctx, document)
	if err != nil || !plan.Valid || plan.Summary.Updated != 2 || plan.Summary.Unchanged != 0 {
		t.Fatalf("premier import: plan=%+v err=%v", plan, err)
	}
	firstVersion := productVersion(t, ctx, pool, first.ID)
	secondVersion := productVersion(t, ctx, pool, second.ID)
	if !firstVersion.After(first.Product.UpdatedAt) || !secondVersion.After(second.Product.UpdatedAt) {
		t.Fatalf("versions Product non avancées: first=%s second=%s", firstVersion, secondVersion)
	}
	if distinct := changedPublicationVersionCount(t, ctx, pool, first.ID, firstVersion); distinct != 2 {
		t.Fatalf("publications modifiées sans version Product finale: %d", distinct)
	}
	if got := productPublicationVersion(t, ctx, pool, second.ID, "INDIVIDUAL"); !got.Equal(secondPublicationBefore) {
		t.Fatalf("publication inchangée bumpée: before=%s after=%s", secondPublicationBefore, got)
	}
	afterFirst := captureProductImportState(t, ctx, pool)
	if afterFirst.Stocks != before.Stocks || afterFirst.LegacyPromotions != before.LegacyPromotions || afterFirst.CatalogPromotions != before.CatalogPromotions {
		t.Fatalf("tables hors import mutées: before=%+v after=%+v", before, afterFirst)
	}

	plan, err = service.ImportProducts(ctx, document)
	if err != nil || !plan.Valid || plan.Summary.Updated != 0 || plan.Summary.Unchanged != 2 {
		t.Fatalf("second import non idempotent: plan=%+v err=%v", plan, err)
	}
	if got := productVersion(t, ctx, pool, first.ID); !got.Equal(firstVersion) {
		t.Fatalf("version bumpée au second import: before=%s after=%s", firstVersion, got)
	}
	if got := productPublicationVersion(t, ctx, pool, second.ID, "INDIVIDUAL"); !got.Equal(secondPublicationBefore) {
		t.Fatalf("publication inchangée modifiée au second import: before=%s after=%s", secondPublicationBefore, got)
	}

	assertValidationFailureRollsBackAll(t, ctx, pool, service, fixture.inactiveTaxID, first.ID, second.ID)
	assertPromotionConflictRollsBackAll(t, ctx, pool, service, first.ID, second.ID)
	assertApplyFailureRollsBackAll(t, ctx, pool, service, first.ID, second.ID)
	assertConcurrentInverseImports(t, ctx, pool, service, repository, first.ID, second.ID)
	for _, options := range mutationRecording.options {
		if options.IsoLevel != pgx.ReadCommitted || options.AccessMode != pgx.ReadWrite {
			t.Fatalf("transaction import attendue READ COMMITTED READ WRITE: %#v", options)
		}
	}
}

func assertPromotionConflictRollsBackAll(t *testing.T, ctx context.Context, pool *pgxpool.Pool, service *products.Service, firstID, secondID int64) {
	t.Helper()
	var publicationID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM catalog_product_publications WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, secondID).Scan(&publicationID); err != nil {
		t.Fatalf("publication promotion: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO catalog_product_promotions(publication_id,promotional_price_cents,active) VALUES($1,425,TRUE)`, publicationID); err != nil {
		t.Fatalf("promotion fixture: %v", err)
	}
	document := importDocumentFromExport(exportForImportTest(t, ctx, products.NewRepository(pool)))
	first, second := importProductIndexes(t, document, firstID, secondID)
	document.Products[first].Name += " promotion rollback"
	document.Products[second].Publications[0].PriceCents = 400
	before := captureProductImportState(t, ctx, pool)
	plan, err := service.ImportProducts(ctx, document)
	if err != nil || plan.Valid || !hasProductImportError(plan.Errors, "promotion_price_conflict") {
		t.Fatalf("conflit promotion incorrect: plan=%+v err=%v", plan, err)
	}
	after := captureProductImportState(t, ctx, pool)
	if before != after {
		t.Fatalf("conflit promotion partiellement écrit: before=%+v after=%+v", before, after)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM catalog_product_promotions WHERE publication_id=$1`, publicationID); err != nil {
		t.Fatalf("retrait promotion fixture: %v", err)
	}
}

func exportForImportTest(t *testing.T, ctx context.Context, repository *products.Repository) []products.ExportProduct {
	t.Helper()
	exported, err := repository.ExportProducts(ctx)
	if err != nil {
		t.Fatalf("export import test: %v", err)
	}
	return exported
}

func importProductIndexes(t *testing.T, document products.ProductImportDocument, firstID, secondID int64) (int, int) {
	t.Helper()
	first, second := -1, -1
	for index, product := range document.Products {
		switch product.ID {
		case firstID:
			first = index
		case secondID:
			second = index
		}
	}
	if first < 0 || second < 0 {
		t.Fatalf("produits import absents: first=%d second=%d", first, second)
	}
	return first, second
}

func assertValidationFailureRollsBackAll(t *testing.T, ctx context.Context, pool *pgxpool.Pool, service *products.Service, inactiveTaxID, firstID, secondID int64) {
	t.Helper()
	document := importDocumentFromExport(exportForImportTest(t, ctx, products.NewRepository(pool)))
	first, second := importProductIndexes(t, document, firstID, secondID)
	document.Products[first].Name += " validation rollback"
	document.Products[second].TaxCategoryID = inactiveTaxID
	before := captureProductImportState(t, ctx, pool)
	plan, err := service.ImportProducts(ctx, document)
	if err != nil || plan.Valid || plan.Summary.Updated != 1 {
		t.Fatalf("échec validation incorrect: plan=%+v err=%v", plan, err)
	}
	after := captureProductImportState(t, ctx, pool)
	if before != after {
		t.Fatalf("échec validation partiellement écrit: before=%+v after=%+v", before, after)
	}
}

func assertApplyFailureRollsBackAll(t *testing.T, ctx context.Context, pool *pgxpool.Pool, service *products.Service, firstID, secondID int64) {
	t.Helper()
	if _, err := pool.Exec(ctx, `CREATE FUNCTION reject_second_import_product() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.id = `+formatTestID(secondID)+` THEN RAISE EXCEPTION 'synthetic import failure'; END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER reject_second_import_product BEFORE UPDATE ON products
FOR EACH ROW EXECUTE FUNCTION reject_second_import_product()`); err != nil {
		t.Fatalf("installation échec synthétique: %v", err)
	}
	document := importDocumentFromExport(exportForImportTest(t, ctx, products.NewRepository(pool)))
	first, second := importProductIndexes(t, document, firstID, secondID)
	document.Products[first].Name += " apply rollback"
	document.Products[second].Name += " apply rollback"
	before := captureProductImportState(t, ctx, pool)
	if _, err := service.ImportProducts(ctx, document); err == nil {
		t.Fatal("échec DB synthétique non propagé")
	}
	after := captureProductImportState(t, ctx, pool)
	if before != after {
		t.Fatalf("échec apply partiellement committé: before=%+v after=%+v", before, after)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER reject_second_import_product ON products; DROP FUNCTION reject_second_import_product()`); err != nil {
		t.Fatalf("retrait échec synthétique: %v", err)
	}
}

func assertConcurrentInverseImports(t *testing.T, ctx context.Context, pool *pgxpool.Pool, service *products.Service, repository *products.Repository, firstID, secondID int64) {
	t.Helper()
	document := importDocumentFromExport(exportForImportTest(t, ctx, repository))
	first, second := importProductIndexes(t, document, firstID, secondID)
	document.Products[first].Name += " concurrent"
	document.Products[second].Name += " concurrent"
	reversed := document
	reversed.Products = append([]products.ProductImportProduct(nil), document.Products...)
	for left, right := 0, len(reversed.Products)-1; left < right; left, right = left+1, right-1 {
		reversed.Products[left], reversed.Products[right] = reversed.Products[right], reversed.Products[left]
	}

	concurrentCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	type result struct {
		plan products.ProductImportPlan
		err  error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	var workers sync.WaitGroup
	for _, candidate := range []products.ProductImportDocument{document, reversed} {
		workers.Add(1)
		go func(input products.ProductImportDocument) {
			defer workers.Done()
			<-start
			plan, err := service.ImportProducts(concurrentCtx, input)
			results <- result{plan: plan, err: err}
		}(candidate)
	}
	close(start)
	workers.Wait()
	close(results)
	updated, unchanged := 0, 0
	for outcome := range results {
		if outcome.err != nil || !outcome.plan.Valid {
			t.Fatalf("import concurrent échoué: plan=%+v err=%v", outcome.plan, outcome.err)
		}
		updated += outcome.plan.Summary.Updated
		unchanged += outcome.plan.Summary.Unchanged
	}
	if updated != 2 || unchanged != 2 {
		t.Fatalf("résultat concurrent incohérent: updated=%d unchanged=%d", updated, unchanged)
	}
}

func productVersion(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id int64) time.Time {
	t.Helper()
	var version time.Time
	if err := pool.QueryRow(ctx, `SELECT updated_at FROM products WHERE id=$1`, id).Scan(&version); err != nil {
		t.Fatalf("version Product %d: %v", id, err)
	}
	return version
}

func productPublicationVersion(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id int64, audience string) time.Time {
	t.Helper()
	var version time.Time
	if err := pool.QueryRow(ctx, `SELECT updated_at FROM catalog_product_publications WHERE product_id=$1 AND customer_type=$2`, id, audience).Scan(&version); err != nil {
		t.Fatalf("version Publication %d/%s: %v", id, audience, err)
	}
	return version
}

func changedPublicationVersionCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id int64, version time.Time) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1 AND updated_at=$2`, id, version).Scan(&count); err != nil {
		t.Fatalf("versions Publication %d: %v", id, err)
	}
	return count
}

func formatTestID(id int64) string {
	return new(big.Int).SetInt64(id).String()
}

func hasProductImportError(errors []products.ProductImportError, code string) bool {
	for _, item := range errors {
		if item.Code == code {
			return true
		}
	}
	return false
}
