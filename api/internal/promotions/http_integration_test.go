package promotions_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	apihttp "foodshop/api/internal/http"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type promotionHTTPValidator struct {
	identity sessions.Identity
	err      error
}

func (v promotionHTTPValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return v.identity, v.err
}

func (v promotionHTTPValidator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if v.err != nil {
		return sessions.Identity{}, v.err
	}
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return v.identity, nil
}

func promotionHTTPRouter(pool *pgxpool.Pool, validator promotionHTTPValidator) *http.ServeMux {
	productRepository := products.NewRepository(pool)
	repository := promotions.NewRepository(pool)
	service := promotions.NewService(repository, productRepository)
	handler := promotions.NewHandler(service).WithAdminService(promotions.NewAdminService(repository, productRepository))
	cookie := auth.CookieConfig{LocalHTTP: true}
	return apihttp.NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(nil), handler, orders.NewHandler(nil), auth.RequireAuthentication(validator, cookie),
		auth.RequireMutationAuthentication(validator, cookie))
}

func promotionHTTPRequest(router http.Handler, method, path, body string, cookie, csrf bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie {
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	}
	if csrf {
		request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	}
	if method == http.MethodPut || method == http.MethodPost || method == http.MethodPatch {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

type promotionHTTPEnvelope struct {
	Promotion struct {
		ID              string  `json:"id"`
		ProductID       string  `json:"product_id"`
		PriceCents      int32   `json:"price_cents"`
		Active          bool    `json:"active"`
		Effective       bool    `json:"effective"`
		StartsAt        *string `json:"starts_at"`
		EndsAt          *string `json:"ends_at"`
		CreatedAt       string  `json:"created_at"`
		UpdatedAt       string  `json:"updated_at"`
		MinimumQuantity *int32  `json:"minimum_quantity"`
	} `json:"promotion"`
}

// Ce scénario remplace uniquement la cryptographie de session. Router, sécurité,
// Handler, Service, Repository Promotions, ProductReader et PostgreSQL sont réels.
func TestPromotionHTTPPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	pool := newPromotionHTTPDatabase(t)
	categoryID, subcategoryID, taxID := createPromotionHTTPParents(t, ctx, pool)
	productID := createPromotionHTTPProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46F-ACTIVE", true)

	admin := promotionHTTPValidator{identity: sessions.Identity{UserID: 1, Role: "ADMIN"}}
	router := promotionHTTPRouter(pool, admin)
	path := "/admin/products/" + fmt.Sprint(productID) + "/promotion"

	response := promotionHTTPRequest(router, http.MethodGet, path, "", true, false)
	if response.Code != 404 {
		t.Fatalf("GET absent: status=%d body=%s", response.Code, response.Body.String())
	}

	createBody := `{"price_cents":800,"minimum_quantity":null,"active":true,"starts_at":null,"ends_at":null}`
	response = promotionHTTPRequest(router, http.MethodPut, path, createBody, true, true)
	if response.Code != 200 {
		t.Fatalf("PUT create refusé: %s", response.Body.String())
	}
	var first promotionHTTPEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Promotion.ID == "" || first.Promotion.ProductID != fmt.Sprint(productID) || first.Promotion.PriceCents != 800 ||
		!first.Promotion.Active || !first.Promotion.Effective || first.Promotion.MinimumQuantity != nil || first.Promotion.StartsAt != nil || first.Promotion.EndsAt != nil {
		t.Fatalf("DTO création incorrect: %+v", first.Promotion)
	}
	var count int
	var dbPrice int32
	var dbActive bool
	if err := pool.QueryRow(ctx, "SELECT COUNT(*), MIN(promotional_price_cents), BOOL_AND(active) FROM product_promotions WHERE product_id=$1", productID).Scan(&count, &dbPrice, &dbActive); err != nil || count != 1 || dbPrice != 800 || !dbActive {
		t.Fatal("promotion créée incorrectement en DB")
	}

	response = promotionHTTPRequest(router, http.MethodGet, path, "", true, false)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"effective":true`) {
		t.Fatal("GET après création incorrect")
	}

	updateBody := `{"price_cents":700,"minimum_quantity":3,"active":false,"starts_at":"2026-09-10T08:00:00+02:00","ends_at":"2026-09-11T08:00:00+02:00"}`
	response = promotionHTTPRequest(router, http.MethodPut, path, updateBody, true, true)
	if response.Code != 200 {
		t.Fatalf("PUT update refusé: %s", response.Body.String())
	}
	var updated promotionHTTPEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	createdAt, err := time.Parse(time.RFC3339Nano, first.Promotion.CreatedAt)
	if err != nil {
		t.Fatal("created_at illisible")
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, updated.Promotion.UpdatedAt)
	if err != nil {
		t.Fatal("updated_at illisible")
	}
	if updated.Promotion.ID != first.Promotion.ID || updated.Promotion.CreatedAt != first.Promotion.CreatedAt ||
		updatedAt.Before(createdAt) || updated.Promotion.PriceCents != 700 || updated.Promotion.MinimumQuantity == nil || *updated.Promotion.MinimumQuantity != 3 ||
		updated.Promotion.Active || updated.Promotion.Effective || updated.Promotion.StartsAt == nil || updated.Promotion.EndsAt == nil {
		t.Fatal("mise à jour promotion incorrecte")
	}
	var runtimeMinimum *int32
	if err := pool.QueryRow(ctx, `SELECT promotion.minimum_quantity FROM catalog_product_promotions promotion
		JOIN catalog_product_publications publication ON publication.id=promotion.publication_id
		WHERE publication.product_id=$1 AND publication.customer_type='INDIVIDUAL'`, productID).Scan(&runtimeMinimum); err != nil || runtimeMinimum == nil || *runtimeMinimum != 3 {
		t.Fatalf("synchronisation legacy threshold incorrecte: minimum=%v err=%v", runtimeMinimum, err)
	}

	for _, price := range []int{1000, 1100} {
		body := fmt.Sprintf(`{"price_cents":%d,"active":true,"starts_at":null,"ends_at":null}`, price)
		response = promotionHTTPRequest(router, http.MethodPut, path, body, true, true)
		if response.Code != 409 {
			t.Fatalf("prix %d doit retourner 409", price)
		}
	}
	for _, body := range []string{
		`{"price_cents":600,"active":true,"starts_at":"2026-09-10T08:00:00Z","ends_at":"2026-09-10T08:00:00Z"}`,
		`{"price_cents":600,"active":true,"starts_at":"2026-09-11T08:00:00Z","ends_at":"2026-09-10T08:00:00Z"}`,
	} {
		response = promotionHTTPRequest(router, http.MethodPut, path, body, true, true)
		if response.Code != 400 {
			t.Fatal("dates invalides doivent retourner 400")
		}
	}
	if err := pool.QueryRow(ctx, "SELECT promotional_price_cents, active FROM product_promotions WHERE product_id=$1", productID).Scan(&dbPrice, &dbActive); err != nil || dbPrice != 700 || dbActive {
		t.Fatal("échec PUT a modifié la promotion")
	}

	if _, err := pool.Exec(ctx, "UPDATE products SET active=FALSE WHERE id=$1", productID); err != nil {
		t.Fatal(err)
	}
	response = promotionHTTPRequest(router, http.MethodPut, path, createBody, true, true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"active":true`) || !strings.Contains(response.Body.String(), `"effective":false`) {
		t.Fatal("promotion du Product inactif incorrecte")
	}
	response = promotionHTTPRequest(router, http.MethodGet, path, "", true, false)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"effective":false`) {
		t.Fatal("GET Product inactif incorrect")
	}

	response = promotionHTTPRequest(router, http.MethodDelete, path, "", true, true)
	if response.Code != 204 || response.Body.Len() != 0 {
		t.Fatal("DELETE incorrect")
	}
	if promotionHTTPRequest(router, http.MethodGet, path, "", true, false).Code != 404 ||
		promotionHTTPRequest(router, http.MethodDelete, path, "", true, true).Code != 204 {
		t.Fatal("GET après DELETE ou second DELETE incorrect")
	}
	var productExists bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM products WHERE id=$1)", productID).Scan(&productExists); err != nil || !productExists {
		t.Fatal("DELETE promotion a supprimé Product")
	}
	if promotionHTTPRequest(router, http.MethodDelete, "/admin/products/9223372036854775807/promotion", "", true, true).Code != 404 {
		t.Fatal("DELETE Product absent incorrect")
	}

	assertPromotionHTTPSecurity(t, pool, path, createBody)
	assertAdminPromotionHTTPMinimumQuantity(t, ctx, pool, router, categoryID, subcategoryID, taxID)
	assertPromotionHTTPOutboxEmpty(t, ctx, pool)
}

func newPromotionHTTPDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration PostgreSQL impossible")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base d'administration interdite : %q", cfg.DBName)
	}
	admin, err := database.Connect(cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	databaseName := fmt.Sprintf("foodshop_promotion_http_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{databaseName}.Sanitize()
	if _, err = admin.Exec(context.Background(), "CREATE DATABASE "+identifier+" TEMPLATE template0"); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("création base isolée impossible: %v", err)
	}
	testConfig := cfg
	testConfig.DBName = databaseName
	migrationConnection, err := database.Connect(testConfig)
	if err != nil {
		t.Fatal("connexion migration isolée impossible")
	}
	if err = migrations.NewRunner(migrationConnection, "../../migrations").Run(); err != nil {
		t.Fatal(err)
	}
	if err = migrationConnection.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connexion pool isolé impossible")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})
	return pool
}

type adminPromotionHTTPDTO struct {
	PromotionID           string `json:"promotion_id"`
	ProductID             string `json:"product_id"`
	PromotionalPriceCents int32  `json:"promotional_price_net_cents"`
	MinimumQuantity       *int32 `json:"minimum_quantity"`
	Active                bool   `json:"active"`
}

type adminPromotionHTTPPage struct {
	Items []struct {
		PromotionID     *string `json:"promotion_id"`
		ProductID       string  `json:"product_id"`
		MinimumQuantity *int32  `json:"minimum_quantity"`
	} `json:"items"`
}

func assertAdminPromotionHTTPMinimumQuantity(t *testing.T, ctx context.Context, pool *pgxpool.Pool, router http.Handler, categoryID, subcategoryID, taxID int64) {
	t.Helper()
	individualProductID := createPromotionHTTPProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46F-ADMIN-INDIVIDUAL", true)
	companyProductID := createPromotionHTTPProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46F-ADMIN-COMPANY", true)
	companyStandardProductID := createPromotionHTTPProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46F-ADMIN-STANDARD-COMPANY", true)
	var companyCategoryID, companySubcategoryID int64
	if err := pool.QueryRow(ctx, `INSERT INTO categories(name,customer_type) VALUES('E2E46F Company Category','COMPANY') RETURNING id`).Scan(&companyCategoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,customer_type) VALUES($1,'E2E46F Company Subcategory','COMPANY') RETURNING id`, companyCategoryID).Scan(&companySubcategoryID); err != nil {
		t.Fatal(err)
	}
	for _, productID := range []int64{companyProductID, companyStandardProductID} {
		if _, err := pool.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
			VALUES($1,'COMPANY',$2,$3,1500,TRUE)`, productID, companyCategoryID, companySubcategoryID); err != nil {
			t.Fatal(err)
		}
	}

	create := func(audience string, productID int64, minimum string) adminPromotionHTTPDTO {
		t.Helper()
		body := fmt.Sprintf(`{"product_id":"%d","promotional_price_net_cents":700,"minimum_quantity":%s,"active":true,"starts_at":null,"ends_at":null}`, productID, minimum)
		response := promotionHTTPRequest(router, http.MethodPost, "/admin/promotions?customer_type="+audience, body, true, true)
		if response.Code != http.StatusCreated {
			t.Fatalf("POST Admin %s refusé: status=%d body=%s", audience, response.Code, response.Body.String())
		}
		var result adminPromotionHTTPDTO
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}

	individual := create("INDIVIDUAL", individualProductID, "null")
	if individual.MinimumQuantity != nil {
		t.Fatalf("promotion standard DTO=%+v", individual)
	}
	listResponse := promotionHTTPRequest(router, http.MethodGet, "/admin/promotions?customer_type=INDIVIDUAL&q=E2E46F-ADMIN-INDIVIDUAL", "", true, false)
	var page adminPromotionHTTPPage
	if listResponse.Code != http.StatusOK || json.Unmarshal(listResponse.Body.Bytes(), &page) != nil || len(page.Items) != 1 || page.Items[0].MinimumQuantity != nil {
		t.Fatalf("liste standard incorrecte: status=%d body=%s", listResponse.Code, listResponse.Body.String())
	}

	patch := func(body string) adminPromotionHTTPDTO {
		t.Helper()
		response := promotionHTTPRequest(router, http.MethodPatch, "/admin/promotions/"+individual.PromotionID+"?customer_type=INDIVIDUAL", body, true, true)
		if response.Code != http.StatusOK {
			t.Fatalf("PATCH Admin refusé: status=%d body=%s", response.Code, response.Body.String())
		}
		var result adminPromotionHTTPDTO
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	threshold := patch(`{"promotional_price_net_cents":690,"minimum_quantity":3,"active":true,"starts_at":null,"ends_at":null}`)
	if threshold.MinimumQuantity == nil || *threshold.MinimumQuantity != 3 {
		t.Fatalf("standard vers threshold=%+v", threshold)
	}
	preserved := patch(`{"promotional_price_net_cents":680,"active":true,"starts_at":null,"ends_at":null}`)
	if preserved.MinimumQuantity == nil || *preserved.MinimumQuantity != 3 {
		t.Fatalf("PATCH sans seuil=%+v", preserved)
	}
	five := patch(`{"promotional_price_net_cents":670,"minimum_quantity":5,"active":true,"starts_at":null,"ends_at":null}`)
	if five.MinimumQuantity == nil || *five.MinimumQuantity != 5 {
		t.Fatalf("threshold 3 vers 5=%+v", five)
	}
	disable := promotionHTTPRequest(router, http.MethodPost, "/admin/promotions/"+individual.PromotionID+"/disable?customer_type=INDIVIDUAL", "", true, true)
	var dbMinimum *int32
	var dbActive bool
	if disable.Code != http.StatusNoContent || pool.QueryRow(ctx, `SELECT minimum_quantity,active FROM catalog_product_promotions WHERE id=$1::bigint`, individual.PromotionID).Scan(&dbMinimum, &dbActive) != nil || dbMinimum == nil || *dbMinimum != 5 || dbActive {
		t.Fatalf("disable a modifié le seuil: status=%d minimum=%v active=%t", disable.Code, dbMinimum, dbActive)
	}
	cleared := patch(`{"promotional_price_net_cents":660,"minimum_quantity":null,"active":false,"starts_at":null,"ends_at":null}`)
	if cleared.MinimumQuantity != nil {
		t.Fatalf("threshold vers standard=%+v", cleared)
	}

	company := create("COMPANY", companyProductID, "3")
	if company.MinimumQuantity == nil || *company.MinimumQuantity != 3 {
		t.Fatalf("promotion Company threshold=%+v", company)
	}
	companyStandard := create("COMPANY", companyStandardProductID, "null")
	if companyStandard.MinimumQuantity != nil {
		t.Fatalf("promotion Company standard=%+v", companyStandard)
	}
	var individualCompanyProductPromotions int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM catalog_product_promotions promotion
		JOIN catalog_product_publications publication ON publication.id=promotion.publication_id
		WHERE publication.product_id=$1 AND publication.customer_type='INDIVIDUAL'`, companyProductID).Scan(&individualCompanyProductPromotions); err != nil || individualCompanyProductPromotions != 0 {
		t.Fatalf("promotion Company a contaminé Individual: count=%d err=%v", individualCompanyProductPromotions, err)
	}
	companyList := promotionHTTPRequest(router, http.MethodGet, "/admin/promotions?customer_type=COMPANY&q=E2E46F-ADMIN-COMPANY", "", true, false)
	page = adminPromotionHTTPPage{}
	if companyList.Code != http.StatusOK || json.Unmarshal(companyList.Body.Bytes(), &page) != nil || len(page.Items) != 1 || page.Items[0].MinimumQuantity == nil || *page.Items[0].MinimumQuantity != 3 {
		t.Fatalf("liste Company incorrecte: status=%d body=%s", companyList.Code, companyList.Body.String())
	}
}

func assertPromotionHTTPSecurity(t *testing.T, pool *pgxpool.Pool, path, body string) {
	t.Helper()
	for _, tc := range []struct {
		name, method, role string
		cookie, csrf       bool
		status             int
	}{
		{"no_session", "GET", "ADMIN", false, false, 401},
		{"user", "GET", "USER", true, false, 403},
		{"employee", "GET", "EMPLOYEE", true, false, 403},
		{"admin_get_no_csrf", "GET", "ADMIN", true, false, 404},
		{"admin_put_no_csrf", "PUT", "ADMIN", true, false, 403},
		{"admin_put_valid_csrf", "PUT", "ADMIN", true, true, 200},
	} {
		router := promotionHTTPRouter(pool, promotionHTTPValidator{identity: sessions.Identity{UserID: 1, Role: tc.role}})
		response := promotionHTTPRequest(router, tc.method, path, body, tc.cookie, tc.csrf)
		if response.Code != tc.status {
			t.Fatalf("sécurité %s: status=%d", tc.name, response.Code)
		}
	}
}

func createPromotionHTTPParents(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (int64, int64, int64) {
	t.Helper()
	var categoryID, subcategoryID, taxID int64
	if err := pool.QueryRow(ctx, "INSERT INTO categories(name) VALUES ('E2E46F Category') RETURNING id").Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO subcategories(category_id,name) VALUES ($1,'E2E46F Subcategory') RETURNING id", categoryID).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO tax_categories(name,rate) VALUES ('E2E46F Tax',8.20) RETURNING id").Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	return categoryID, subcategoryID, taxID
}

func createPromotionHTTPProduct(t *testing.T, ctx context.Context, pool *pgxpool.Pool, categoryID, subcategoryID, taxID int64, reference string, active bool) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO products
        (reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
        VALUES ($1,$1,$2,$3,1000,'PIECE',$4,0,$5) RETURNING id`,
		reference, categoryID, subcategoryID, taxID, active).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO stocks(product_id,quantity) VALUES ($1,0)", id); err != nil {
		t.Fatal(err)
	}
	return id
}

func assertPromotionHTTPOutboxEmpty(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key LIKE 'products/e2e46f/%'").Scan(&count); err != nil || count != 0 {
		t.Fatal("les Promotions ont créé une tâche Outbox")
	}
}

func cleanupPromotionHTTP(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	statements := []string{
		"DELETE FROM file_deletion_outbox WHERE storage_key LIKE 'products/e2e46f/%'",
		"DELETE FROM stock_movements WHERE product_reference LIKE 'E2E46F-%'",
		"DELETE FROM stocks WHERE product_id IN (SELECT id FROM products WHERE reference LIKE 'E2E46F-%')",
		"DELETE FROM products WHERE reference LIKE 'E2E46F-%'",
		"DELETE FROM subcategories WHERE name='E2E46F Subcategory'",
		"DELETE FROM categories WHERE name='E2E46F Category'",
		"DELETE FROM tax_categories WHERE name='E2E46F Tax'",
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("cleanup E2E46F: %v", err)
		}
	}
}
