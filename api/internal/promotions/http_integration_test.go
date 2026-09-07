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
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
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
	handler := promotions.NewHandler(service)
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
	if method == http.MethodPut {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

type promotionHTTPEnvelope struct {
	Promotion struct {
		ID         string  `json:"id"`
		ProductID  string  `json:"product_id"`
		PriceCents int32   `json:"price_cents"`
		Active     bool    `json:"active"`
		Effective  bool    `json:"effective"`
		StartsAt   *string `json:"starts_at"`
		EndsAt     *string `json:"ends_at"`
		CreatedAt  string  `json:"created_at"`
		UpdatedAt  string  `json:"updated_at"`
	} `json:"promotion"`
}

// Ce scénario remplace uniquement la cryptographie de session. Router, sécurité,
// Handler, Service, Repository Promotions, ProductReader et PostgreSQL sont réels.
func TestPromotionHTTPPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base de test interdite : %q", cfg.DBName)
	}
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion à foodshop impossible")
	}
	t.Cleanup(pool.Close)
	cleanupPromotionHTTP(t, ctx, pool)
	t.Cleanup(func() { cleanupPromotionHTTP(t, context.Background(), pool) })
	categoryID, subcategoryID, taxID := createPromotionHTTPParents(t, ctx, pool)
	productID := createPromotionHTTPProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46F-ACTIVE", true)

	admin := promotionHTTPValidator{identity: sessions.Identity{UserID: 1, Role: "ADMIN"}}
	router := promotionHTTPRouter(pool, admin)
	path := "/admin/products/" + fmt.Sprint(productID) + "/promotion"

	response := promotionHTTPRequest(router, http.MethodGet, path, "", true, false)
	if response.Code != 404 {
		t.Fatalf("GET absent: status=%d body=%s", response.Code, response.Body.String())
	}

	createBody := `{"price_cents":800,"active":true,"starts_at":null,"ends_at":null}`
	response = promotionHTTPRequest(router, http.MethodPut, path, createBody, true, true)
	if response.Code != 200 {
		t.Fatalf("PUT create refusé: %s", response.Body.String())
	}
	var first promotionHTTPEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Promotion.ID == "" || first.Promotion.ProductID != fmt.Sprint(productID) || first.Promotion.PriceCents != 800 ||
		!first.Promotion.Active || !first.Promotion.Effective || first.Promotion.StartsAt != nil || first.Promotion.EndsAt != nil {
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

	updateBody := `{"price_cents":700,"active":false,"starts_at":"2026-09-10T08:00:00+02:00","ends_at":"2026-09-11T08:00:00+02:00"}`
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
		updatedAt.Before(createdAt) || updated.Promotion.PriceCents != 700 ||
		updated.Promotion.Active || updated.Promotion.Effective || updated.Promotion.StartsAt == nil || updated.Promotion.EndsAt == nil {
		t.Fatal("mise à jour promotion incorrecte")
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
	assertPromotionHTTPOutboxEmpty(t, ctx, pool)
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
