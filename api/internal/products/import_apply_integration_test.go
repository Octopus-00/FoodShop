package products_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/products"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type productImportV2Validator struct{ adminID int64 }

func (v productImportV2Validator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return sessions.Identity{UserID: v.adminID, Role: "ADMIN"}, nil
}

type productImportV2HTTPResult struct {
	Valid   bool `json:"valid"`
	Summary struct {
		Total, Created, Updated, Unchanged int
	} `json:"summary"`
	Operations []struct {
		Operation     string   `json:"operation"`
		ImportID      string   `json:"import_id"`
		ID            string   `json:"id"`
		Reference     string   `json:"reference"`
		Name          string   `json:"name"`
		CustomerTypes []string `json:"customer_types"`
		Fields        []string `json:"fields"`
	} `json:"operations"`
}

// Les exécutions concurrentes couvrent même clé/même hash, même clé/hash différent et rollback
// injecté. Une seule application peut publier ses créations et mises à jour.
func TestProductImportV2ApplyCreatesReplaysConflictsAndSerializes(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "productimportv2", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL temporaire impossible")
	}
	t.Cleanup(pool.Close)

	fixture := createFixtureParents(t, ctx, pool)
	adminID := insertProductImportV2Admin(t, ctx, pool)
	service := products.NewProductService(products.NewRepository(pool), nil, nil)
	handler := productImportV2HTTPHandler(service, adminID)
	body := productImportV2CreateBody(fixture, "set-a")

	beforeProducts := countProductImportV2(t, ctx, pool, "products")
	firstStatus, firstBody := executeProductImportV2(t, handler, body, "set-key")
	if firstStatus != http.StatusOK {
		t.Fatalf("premier PUT V2 status=%d body=%s", firstStatus, firstBody)
	}
	first := decodeProductImportV2Result(t, firstBody)
	if !first.Valid || first.Summary.Total != 3 || first.Summary.Created != 3 || first.Summary.Updated != 0 || first.Summary.Unchanged != 0 || len(first.Operations) != 3 {
		t.Fatalf("résultat Create V2 incorrect: %+v", first)
	}
	assertProductImportV2Creates(t, ctx, pool, first, beforeProducts, fixture)
	assertProductImportV2Execution(t, ctx, pool, adminID, "set-key", 1)

	replayStatus, replayBody := executeProductImportV2(t, handler, body, "set-key")
	if replayStatus != http.StatusOK || replayBody != firstBody {
		t.Fatalf("replay divergent: status=%d first=%s replay=%s", replayStatus, firstBody, replayBody)
	}
	if got := countProductImportV2(t, ctx, pool, "products"); got != beforeProducts+3 {
		t.Fatalf("replay a recréé des Products: %d", got)
	}

	conflictStatus, conflictBody := executeProductImportV2(t, handler, body+" ", "set-key")
	if conflictStatus != http.StatusConflict || !strings.Contains(conflictBody, `"code":"idempotency_conflict"`) {
		t.Fatalf("conflit idempotence incorrect: status=%d body=%s", conflictStatus, conflictBody)
	}
	if got := countProductImportV2(t, ctx, pool, "products"); got != beforeProducts+3 {
		t.Fatalf("conflit a muté Products: %d", got)
	}

	differentKeyStatus, _ := executeProductImportV2(t, handler, body, "set-key-2")
	if differentKeyStatus != http.StatusOK || countProductImportV2(t, ctx, pool, "products") != beforeProducts+6 {
		t.Fatal("même document avec clé différente n'a pas créé une opération distincte")
	}

	concurrentBody := productImportV2SingleCreateBody(fixture, "concurrent", "INDIVIDUAL", fixture.categoryID, fixture.subcategoryID)
	concurrentBefore := countProductImportV2(t, ctx, pool, "products")
	start := make(chan struct{})
	type response struct {
		status int
		body   string
	}
	responses := make(chan response, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			status, responseBody := executeProductImportV2(t, handler, concurrentBody, "concurrent-key")
			responses <- response{status, responseBody}
		}()
	}
	close(start)
	workers.Wait()
	close(responses)
	var concurrentResponses []response
	for item := range responses {
		concurrentResponses = append(concurrentResponses, item)
	}
	if len(concurrentResponses) != 2 || concurrentResponses[0].status != http.StatusOK || concurrentResponses[1].status != http.StatusOK || concurrentResponses[0].body != concurrentResponses[1].body {
		t.Fatalf("replay concurrent incorrect: %+v", concurrentResponses)
	}
	if got := countProductImportV2(t, ctx, pool, "products"); got != concurrentBefore+1 {
		t.Fatalf("replay concurrent a créé %d Products au lieu de 1", got-concurrentBefore)
	}
	assertProductImportV2Execution(t, ctx, pool, adminID, "concurrent-key", 1)
}

func TestProductImportV2ApplyRollsBackUpdatesCreatesAndExecution(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "importv2rollback", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL temporaire impossible")
	}
	t.Cleanup(pool.Close)
	fixture := createFixtureParents(t, ctx, pool)
	adminID := insertProductImportV2Admin(t, ctx, pool)
	repository := products.NewRepository(pool)
	existing, err := repository.CreateAdmin(ctx, fixture.params("V2-ROLLBACK", "Avant rollback", "0", true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `CREATE FUNCTION reject_v2_import_create() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN IF NEW.name = 'Create doit échouer' THEN RAISE EXCEPTION 'synthetic V2 create failure'; END IF; RETURN NEW; END $$;
CREATE TRIGGER reject_v2_import_create BEFORE INSERT ON products FOR EACH ROW EXECUTE FUNCTION reject_v2_import_create()`); err != nil {
		t.Fatal(err)
	}
	service := products.NewProductService(repository, nil, nil)
	handler := productImportV2HTTPHandler(service, adminID)
	version := existing.UpdatedAt.UTC().Format(time.RFC3339Nano)
	body := fmt.Sprintf(`{"schema_version":2,"product_count":3,"products":[%s,%s,%s]}`,
		productImportV2UpdateJSON(existing.ID, existing.Reference, version, "Après rollback", fixture),
		productImportV2CreateJSON("rollback-first", "Create doit rollback", "INDIVIDUAL", fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID),
		productImportV2CreateJSON("rollback-create", "Create doit échouer", "INDIVIDUAL", fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID))
	before := captureProductImportState(t, ctx, pool)
	status, _ := executeProductImportV2(t, handler, body, "rollback-key")
	if status != http.StatusInternalServerError {
		t.Fatalf("échec synthétique status=%d", status)
	}
	after := captureProductImportState(t, ctx, pool)
	if before != after {
		t.Fatalf("rollback V2 partiel: before=%+v after=%+v", before, after)
	}
	assertProductImportV2Execution(t, ctx, pool, adminID, "rollback-key", 0)

	if _, err = pool.Exec(ctx, `CREATE FUNCTION reject_v2_import_execution() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN IF NEW.idempotency_key = 'execution-failure' THEN RAISE EXCEPTION 'synthetic V2 execution failure'; END IF; RETURN NEW; END $$;
CREATE TRIGGER reject_v2_import_execution BEFORE INSERT ON product_import_executions FOR EACH ROW EXECUTE FUNCTION reject_v2_import_execution()`); err != nil {
		t.Fatal(err)
	}
	executionFailureBody := productImportV2SingleCreateBody(fixture, "execution-failure", "INDIVIDUAL", fixture.categoryID, fixture.subcategoryID)
	beforeExecutionFailure := captureProductImportState(t, ctx, pool)
	status, _ = executeProductImportV2(t, handler, executionFailureBody, "execution-failure")
	if status != http.StatusInternalServerError {
		t.Fatalf("échec insertion execution status=%d", status)
	}
	afterExecutionFailure := captureProductImportState(t, ctx, pool)
	if beforeExecutionFailure != afterExecutionFailure {
		t.Fatalf("échec insertion execution n'a pas rollback le Create: before=%+v after=%+v", beforeExecutionFailure, afterExecutionFailure)
	}
	assertProductImportV2Execution(t, ctx, pool, adminID, "execution-failure", 0)
}

func productImportV2HTTPHandler(service *products.Service, adminID int64) http.Handler {
	cookie := auth.CookieConfig{LocalHTTP: true}
	return auth.RequireMutationAuthentication(productImportV2Validator{adminID: adminID}, cookie)(
		auth.RequireAdmin(http.HandlerFunc(products.NewHandler(service).Import)),
	)
}

func executeProductImportV2(t *testing.T, handler http.Handler, body, key string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	request.Header.Set("Idempotency-Key", key)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response.Code, response.Body.String()
}

func productImportV2CreateBody(fixture fixtureParents, prefix string) string {
	individual := productImportV2CreateJSON(prefix+"-individual", "Import Individual", "INDIVIDUAL", fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID)
	company := productImportV2CreateJSON(prefix+"-company", "Import Company", "COMPANY", fixture.companyCategoryID, fixture.companySubcategoryID, fixture.taxCategoryID)
	both := fmt.Sprintf(`{"operation":"create","import_id":%q,"name":"Import Both","detail":null,"unit":"BOUTEILLE","unit_quantity":null,"unit_content_value":"750","unit_content_unit":"ML","weight_kg":null,"origin":"CH","tax_category_id":%q,"minimum_stock":"2","publications":[{"customer_type":"COMPANY","category_id":%q,"subcategory_id":%q,"price_cents":900,"active":false},{"customer_type":"INDIVIDUAL","category_id":%q,"subcategory_id":%q,"price_cents":850,"active":true}]}`,
		prefix+"-both", strconv.FormatInt(fixture.taxCategoryID, 10), strconv.FormatInt(fixture.companyCategoryID, 10), strconv.FormatInt(fixture.companySubcategoryID, 10), strconv.FormatInt(fixture.categoryID, 10), strconv.FormatInt(fixture.subcategoryID, 10))
	return fmt.Sprintf(`{"schema_version":2,"product_count":3,"products":[%s,%s,%s]}`, individual, company, both)
}

func productImportV2SingleCreateBody(fixture fixtureParents, importID, audience string, categoryID, subcategoryID int64) string {
	return fmt.Sprintf(`{"schema_version":2,"product_count":1,"products":[%s]}`,
		productImportV2CreateJSON(importID, "Import "+importID, audience, categoryID, subcategoryID, fixture.taxCategoryID))
}

func productImportV2CreateJSON(importID, name, audience string, categoryID, subcategoryID, taxID int64) string {
	return fmt.Sprintf(`{"operation":"create","import_id":%q,"name":%q,"detail":null,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":%q,"minimum_stock":"0","publications":[{"customer_type":%q,"category_id":%q,"subcategory_id":%q,"price_cents":500,"active":true}]}`,
		importID, name, strconv.FormatInt(taxID, 10), audience, strconv.FormatInt(categoryID, 10), strconv.FormatInt(subcategoryID, 10))
}

func productImportV2UpdateJSON(id int64, reference, version, name string, fixture fixtureParents) string {
	return fmt.Sprintf(`{"operation":"update","id":%q,"reference":%q,"expected_updated_at":%q,"name":%q,"detail":null,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":%q,"minimum_stock":"0","publications":[{"customer_type":"INDIVIDUAL","category_id":%q,"subcategory_id":%q,"price_cents":450,"active":true}]}`,
		strconv.FormatInt(id, 10), reference, version, name, strconv.FormatInt(fixture.taxCategoryID, 10), strconv.FormatInt(fixture.categoryID, 10), strconv.FormatInt(fixture.subcategoryID, 10))
}

func decodeProductImportV2Result(t *testing.T, body string) productImportV2HTTPResult {
	t.Helper()
	var result productImportV2HTTPResult
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("réponse V2 invalide: %v body=%s", err, body)
	}
	return result
}

func assertProductImportV2Creates(t *testing.T, ctx context.Context, pool *pgxpool.Pool, result productImportV2HTTPResult, before int, fixture fixtureParents) {
	t.Helper()
	if got := countProductImportV2(t, ctx, pool, "products"); got != before+3 {
		t.Fatalf("Products créés=%d attendu=%d", got, before+3)
	}
	wantPublications := map[string]int{"set-a-individual": 1, "set-a-company": 1, "set-a-both": 2}
	wantPublicationState := map[string]map[string]struct {
		categoryID, subcategoryID int64
		priceCents                int
		active                    bool
	}{
		"set-a-individual": {"INDIVIDUAL": {fixture.categoryID, fixture.subcategoryID, 500, true}},
		"set-a-company":    {"COMPANY": {fixture.companyCategoryID, fixture.companySubcategoryID, 500, true}},
		"set-a-both": {
			"INDIVIDUAL": {fixture.categoryID, fixture.subcategoryID, 850, true},
			"COMPANY":    {fixture.companyCategoryID, fixture.companySubcategoryID, 900, false},
		},
	}
	references := make(map[string]struct{}, 3)
	for _, operation := range result.Operations {
		id, err := strconv.ParseInt(operation.ID, 10, 64)
		if err != nil || id <= 0 || operation.Reference == "" {
			t.Fatalf("identité serveur Create invalide: %+v", operation)
		}
		if _, duplicate := references[operation.Reference]; duplicate {
			t.Fatalf("référence serveur dupliquée: %s", operation.Reference)
		}
		references[operation.Reference] = struct{}{}
		var stock string
		var imagePath *string
		if err = pool.QueryRow(ctx, `SELECT stock.quantity::text,product.image_path FROM products product JOIN stocks stock ON stock.product_id=product.id WHERE product.id=$1`, id).Scan(&stock, &imagePath); err != nil || stock != "0.000" || imagePath != nil {
			t.Fatalf("état Product/stock %d invalide: stock=%q image=%v err=%v", id, stock, imagePath, err)
		}
		var publicationCount, movementCount int
		if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1`, id).Scan(&publicationCount); err != nil || publicationCount != wantPublications[operation.ImportID] {
			t.Fatalf("publications %s=%d err=%v", operation.ImportID, publicationCount, err)
		}
		rows, queryErr := pool.Query(ctx, `SELECT customer_type::text,category_id,subcategory_id,price_cents,active
            FROM catalog_product_publications WHERE product_id=$1 ORDER BY customer_type`, id)
		if queryErr != nil {
			t.Fatal(queryErr)
		}
		seen := 0
		for rows.Next() {
			var audience string
			var categoryID, subcategoryID int64
			var priceCents int
			var active bool
			if scanErr := rows.Scan(&audience, &categoryID, &subcategoryID, &priceCents, &active); scanErr != nil {
				rows.Close()
				t.Fatal(scanErr)
			}
			want, exists := wantPublicationState[operation.ImportID][audience]
			if !exists || categoryID != want.categoryID || subcategoryID != want.subcategoryID || priceCents != want.priceCents || active != want.active {
				rows.Close()
				t.Fatalf("publication finale inattendue import_id=%s audience=%s: category=%d subcategory=%d price=%d active=%t", operation.ImportID, audience, categoryID, subcategoryID, priceCents, active)
			}
			seen++
		}
		rows.Close()
		if rows.Err() != nil || seen != wantPublications[operation.ImportID] {
			t.Fatalf("lecture publications %s: seen=%d err=%v", operation.ImportID, seen, rows.Err())
		}
		if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE product_id=$1`, id).Scan(&movementCount); err != nil || movementCount != 0 {
			t.Fatalf("mouvement stock nul créé: count=%d err=%v", movementCount, err)
		}
	}
}

func assertProductImportV2Execution(t *testing.T, ctx context.Context, pool *pgxpool.Pool, adminID int64, key string, want int) {
	t.Helper()
	var count int
	var resultText string
	err := pool.QueryRow(ctx, `SELECT COUNT(*),COALESCE(MAX(result_json::text),'') FROM product_import_executions WHERE admin_user_id=$1 AND idempotency_key=$2`, adminID, key).Scan(&count, &resultText)
	if err != nil || count != want {
		t.Fatalf("execution %s count=%d want=%d err=%v", key, count, want, err)
	}
	if want == 1 && (strings.Contains(resultText, "import_id") || !strings.Contains(resultText, "document_index")) {
		t.Fatalf("résultat interne persiste une mauvaise corrélation: %s", resultText)
	}
}

func countProductImportV2(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) int {
	t.Helper()
	if table != "products" {
		t.Fatalf("table de test non autorisée: %s", table)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func insertProductImportV2Admin(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active)
        VALUES('product-import-v2-admin@example.invalid','hash','Import','Admin','INDIVIDUAL','ADMIN',TRUE) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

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
