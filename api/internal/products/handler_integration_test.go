package products_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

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
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/testdb"
	"github.com/joho/godotenv"
)

type e2eProductValidator struct{ identity sessions.Identity }

func (v e2eProductValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return v.identity, nil
}
func (v e2eProductValidator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return v.identity, nil
}

// Ce scénario traverse le vrai Router, les middlewares, le Handler, le Service
// et le Repository. Seule la cryptographie de session est remplacée, déjà testée
// dans le package sessions ; toutes les écritures métier utilisent PostgreSQL.
func TestProductHTTPIntegration(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "products", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion à foodshop impossible")
	}
	t.Cleanup(pool.Close)
	cleanupFixtures(t, ctx, pool)
	t.Cleanup(func() { cleanupFixtures(t, context.Background(), pool) })
	fixture := createFixtureParents(t, ctx, pool)

	categoryRepository := categories.NewRepository(pool)
	subcategoryRepository := subcategories.NewRepository(pool)
	productRepository := products.NewRepository(pool)
	storageRoot := t.TempDir()
	imageStore, err := storage.NewLocalImageStore(storageRoot)
	if err != nil {
		t.Fatal("stockage image de test impossible")
	}
	service := products.NewProductService(productRepository, categoryRepository, subcategoryRepository, imageStore)
	handler := products.NewHandler(service)
	cookie := auth.CookieConfig{LocalHTTP: true}
	validator := e2eProductValidator{identity: sessions.Identity{UserID: fixture.userID, Role: "ADMIN"}}
	router := apihttp.NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		handler, promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cookie), auth.RequireMutationAuthentication(validator, cookie))

	created := e2ePostProduct(t, router, fixture, "E2E45I-HTTP", "HTTP Before", "5.500")
	if !regexp.MustCompile(`^P[0-9]{6,}$`).MatchString(created.Reference) || created.Name != "HTTP Before" {
		t.Fatal("réponse POST incorrecte")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stocks WHERE product_id=$1", created.ID, 1)
	assertNumeric(t, ctx, pool, "SELECT quantity FROM stocks WHERE product_id=$1", created.ID, "0")
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_id=$1", created.ID, 0)
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM product_promotions WHERE product_id=$1", created.ID, 0)

	response := e2eRequest(t, router, http.MethodGet, "/admin/products/"+fmt.Sprint(created.ID), "", false)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"reference":"`+created.Reference+`"`) || !strings.Contains(response.Body.String(), `"current_stock":"0`) {
		t.Fatal("GET produit incorrect")
	}
	var detail e2eProductResponse
	if err := json.Unmarshal(response.Body.Bytes(), &detail); err != nil {
		t.Fatal("GET produit illisible")
	}
	patch := fmt.Sprintf(`{"name":"HTTP Edited","category_id":"%d","subcategory_id":"%d","price_cents":550,"unit":"PIECE","tax_category_id":"%d","minimum_stock":"3.000","origin":"CH","expected_updated_at":%q}`,
		fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID, detail.Product.UpdatedAt)
	response = e2eRequest(t, router, http.MethodPatch, "/admin/products/"+fmt.Sprint(created.ID), patch, true)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"reference":"`+created.Reference+`"`) || !strings.Contains(response.Body.String(), `"active":true`) {
		t.Fatalf("PATCH produit incorrect: %d %s", response.Code, response.Body.String())
	}
	var edited e2eProductResponse
	if err := json.Unmarshal(response.Body.Bytes(), &edited); err != nil {
		t.Fatal("PATCH produit illisible")
	}
	stateBody := fmt.Sprintf(`{"expected_updated_at":%q}`, edited.Product.UpdatedAt)
	response = e2eRequest(t, router, http.MethodPost, "/admin/products/"+fmt.Sprint(created.ID)+"/deactivate", stateBody, true)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"active":false`) {
		t.Fatalf("désactivation incorrecte: %d %s", response.Code, response.Body.String())
	}
	var inactive struct {
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &inactive); err != nil {
		t.Fatal("désactivation illisible")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM catalog_product_publications WHERE product_id=$1 AND customer_type='INDIVIDUAL' AND active=FALSE", created.ID, 1)
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stocks WHERE product_id=$1", created.ID, 1)
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_id=$1", created.ID, 0)
	response = e2eRequest(t, router, http.MethodPost, "/admin/products/"+fmt.Sprint(created.ID)+"/deactivate", fmt.Sprintf(`{"expected_updated_at":%q}`, inactive.UpdatedAt), true)
	if response.Code != http.StatusConflict {
		t.Fatal("désactivation répétée non refusée")
	}
	response = e2eRequest(t, router, http.MethodPost, "/admin/products/"+fmt.Sprint(created.ID)+"/activate", fmt.Sprintf(`{"expected_updated_at":%q}`, inactive.UpdatedAt), true)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"active":true`) {
		t.Fatal("réactivation incorrecte")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stocks WHERE product_id=$1", created.ID, 1)
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_id=$1", created.ID, 0)
	response = e2eRequest(t, router, http.MethodPatch, "/admin/products/"+fmt.Sprint(created.ID), patch, true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"stale_product"`) {
		t.Fatal("version obsolète non refusée")
	}
	response = e2eRequest(t, router, http.MethodGet, "/admin/products?q=HTTP%20Edited", "", false)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"total":"1"`) || !strings.Contains(response.Body.String(), `"reference":"`+created.Reference+`"`) {
		t.Fatal("LIST produit incorrecte")
	}

	update := fmt.Sprintf(`{"name":"HTTP After","category_id":"%d","subcategory_id":"%d","price_cents":999,"unit":"COLIS","tax_category_id":"%d","minimum_stock":"2.000","active":false}`,
		fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID)
	response = e2eRequest(t, router, http.MethodPut, "/admin/products/"+fmt.Sprint(created.ID), update, true)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"name":"HTTP After"`) || !strings.Contains(response.Body.String(), `"reference":"`+created.Reference+`"`) {
		t.Fatal("PUT produit incorrect")
	}

	promotionProduct := e2ePostProduct(t, router, fixture, "E2E45I-HTTP-PROMOTION", "HTTP Promotion", "0")
	if _, err := pool.Exec(ctx, "UPDATE products SET price_cents=1000 WHERE id=$1", promotionProduct.ID); err != nil {
		t.Fatal("préparation prix normal impossible")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO product_promotions
		(product_id,promotional_price_cents,active) VALUES ($1,800,TRUE)`, promotionProduct.ID); err != nil {
		t.Fatal("préparation promotion impossible")
	}
	conflictingUpdate := fmt.Sprintf(`{"name":"HTTP Promotion","category_id":"%d","subcategory_id":"%d","price_cents":700,"unit":"PIECE","tax_category_id":"%d","minimum_stock":"0","active":true}`,
		fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID)
	response = e2eRequest(t, router, http.MethodPut, "/admin/products/"+fmt.Sprint(promotionProduct.ID), conflictingUpdate, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("PUT sous promotion status=%d body=%s", response.Code, response.Body.String())
	}
	assertProductPromotionState(t, ctx, pool, promotionProduct.ID, 1000, 800, true)
	acceptedUpdate := fmt.Sprintf(`{"name":"HTTP Promotion Accepted","category_id":"%d","subcategory_id":"%d","price_cents":900,"unit":"PIECE","tax_category_id":"%d","minimum_stock":"0","active":true}`,
		fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID)
	response = e2eRequest(t, router, http.MethodPut, "/admin/products/"+fmt.Sprint(promotionProduct.ID), acceptedUpdate, true)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"price_cents":900`) {
		t.Fatalf("PUT au-dessus promotion status=%d body=%s", response.Code, response.Body.String())
	}
	assertProductPromotionState(t, ctx, pool, promotionProduct.ID, 900, 800, true)

	response = e2eRequest(t, router, http.MethodDelete, "/admin/products/"+fmt.Sprint(created.ID), "", true)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatal("DELETE sans image incorrect")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key LIKE 'products/e2e45i/%'", noArg(), 0)

	imageProduct := e2ePostProduct(t, router, fixture, "E2E45I-HTTP-UPLOAD", "HTTP Upload", "0")
	if imageProduct.ImageURL != "/admin/products/"+fmt.Sprint(imageProduct.ID)+"/image" {
		t.Fatal("image_url E2E incorrecte")
	}
	defaultResponse := e2eReadImage(t, router, imageProduct.ID)
	defaultETag := defaultResponse.Header().Get("ETag")
	if defaultResponse.Code != 200 || defaultResponse.Header().Get("Content-Type") != "image/png" || defaultETag == "" {
		t.Fatal("GET default E2E incorrect")
	}
	if _, _, err := image.Decode(bytes.NewReader(defaultResponse.Body.Bytes())); err != nil {
		t.Fatal("default E2E non décodable")
	}
	jpegData := encodedImage(t, "jpeg")
	response = e2eImageRequest(t, router, http.MethodPut, imageProduct.ID, "first.any", jpegData)
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "image_path") || strings.Contains(response.Body.String(), "storage_key") {
		t.Fatal("premier PUT image incorrect")
	}
	var firstImageKey string
	if err := pool.QueryRow(ctx, "SELECT image_path FROM products WHERE id=$1", imageProduct.ID).Scan(&firstImageKey); err != nil || !strings.HasPrefix(firstImageKey, fmt.Sprintf("products/%d/", imageProduct.ID)) || !strings.HasSuffix(firstImageKey, ".jpg") {
		t.Fatal("première storage_key incorrecte")
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM file_deletion_outbox WHERE storage_key=$1", firstImageKey)
	})
	if _, err := os.Stat(filepath.Join(storageRoot, filepath.FromSlash(firstImageKey))); err != nil {
		t.Fatal("première image physique absente")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(firstImageKey), 0)
	jpegResponse := e2eReadImage(t, router, imageProduct.ID)
	jpegETag := jpegResponse.Header().Get("ETag")
	if jpegResponse.Code != 200 || jpegResponse.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(jpegResponse.Body.Bytes(), jpegData) || jpegETag == defaultETag {
		t.Fatal("GET JPEG E2E incorrect")
	}

	pngData := encodedImage(t, "png")
	response = e2eImageRequest(t, router, http.MethodPut, imageProduct.ID, "second.wrong", pngData)
	if response.Code != http.StatusOK {
		t.Fatal("remplacement image HTTP refusé")
	}
	var secondImageKey string
	if err := pool.QueryRow(ctx, "SELECT image_path FROM products WHERE id=$1", imageProduct.ID).Scan(&secondImageKey); err != nil || secondImageKey == firstImageKey || !strings.HasSuffix(secondImageKey, ".png") {
		t.Fatal("remplacement storage_key incorrect")
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM file_deletion_outbox WHERE storage_key=$1", secondImageKey)
	})
	if _, err := os.Stat(filepath.Join(storageRoot, filepath.FromSlash(firstImageKey))); err != nil {
		t.Fatal("ancienne image supprimée avant worker")
	}
	if _, err := os.Stat(filepath.Join(storageRoot, filepath.FromSlash(secondImageKey))); err != nil {
		t.Fatal("nouvelle image physique absente")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(firstImageKey), 1)
	pngResponse := e2eReadImage(t, router, imageProduct.ID)
	pngETag := pngResponse.Header().Get("ETag")
	if pngResponse.Code != 200 || pngResponse.Header().Get("Content-Type") != "image/png" || !bytes.Equal(pngResponse.Body.Bytes(), pngData) || pngETag == jpegETag {
		t.Fatal("GET PNG E2E incorrect")
	}

	response = e2eImageRequest(t, router, http.MethodDelete, imageProduct.ID, "", nil)
	if response.Code != http.StatusNoContent {
		t.Fatal("DELETE image refusé")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM products WHERE id=$1 AND image_path IS NULL", imageProduct.ID, 1)
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(secondImageKey), 1)
	if _, err := os.Stat(filepath.Join(storageRoot, filepath.FromSlash(secondImageKey))); err != nil {
		t.Fatal("image supprimée sans worker")
	}
	response = e2eImageRequest(t, router, http.MethodDelete, imageProduct.ID, "", nil)
	if response.Code != http.StatusNoContent {
		t.Fatal("second DELETE image non idempotent")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(secondImageKey), 1)
	afterDelete := e2eReadImage(t, router, imageProduct.ID)
	if afterDelete.Code != 200 || afterDelete.Header().Get("ETag") != defaultETag || !bytes.Equal(afterDelete.Body.Bytes(), defaultResponse.Body.Bytes()) {
		t.Fatal("retour image default incorrect")
	}

	missing := e2ePostProduct(t, router, fixture, "E2E45I-HTTP-MISSING", "HTTP Missing", "0")
	response = e2eImageRequest(t, router, http.MethodPut, missing.ID, "missing.jpg", jpegData)
	if response.Code != 200 {
		t.Fatal("préparation fichier manquant impossible")
	}
	var missingKey string
	if err := pool.QueryRow(ctx, "SELECT image_path FROM products WHERE id=$1", missing.ID).Scan(&missingKey); err != nil {
		t.Fatal("clé fichier manquant absente")
	}
	missingPath := filepath.Join(storageRoot, filepath.FromSlash(missingKey))
	if err := os.Remove(missingPath); err != nil {
		t.Fatal("suppression fixture fichier impossible")
	}
	missingResponse := e2eReadImage(t, router, missing.ID)
	if missingResponse.Code != 500 || strings.Contains(missingResponse.Body.String(), missingKey) || strings.Contains(missingResponse.Body.String(), storageRoot) {
		t.Fatal("fichier custom absent masqué ou chemin exposé")
	}

	withImage := e2ePostProduct(t, router, fixture, "E2E45I-HTTP-IMAGE", "HTTP Image", "0")
	imageKey := "products/e2e45i/http-custom.webp"
	if _, err := pool.Exec(ctx, "UPDATE products SET image_path=$2 WHERE id=$1", withImage.ID, imageKey); err != nil {
		t.Fatal("fixture image impossible")
	}
	response = e2eRequest(t, router, http.MethodDelete, "/admin/products/"+fmt.Sprint(withImage.ID), "", true)
	if response.Code != http.StatusNoContent {
		t.Fatal("DELETE avec image incorrect")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM file_deletion_outbox WHERE storage_key=$1", int64Arg(imageKey), 1)

	history := e2ePostProduct(t, router, fixture, "E2E45I-HTTP-HISTORY", "HTTP History", "2.000")
	response = e2eRequest(t, router, http.MethodDelete, "/admin/products/"+fmt.Sprint(history.ID), "", true)
	if response.Code != http.StatusNoContent {
		t.Fatal("DELETE historique incorrect")
	}
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_reference=$1 AND product_id IS NULL", int64Arg(history.Reference), 0)
}

type e2eProductResponse struct {
	Product struct {
		ID           string `json:"id"`
		Reference    string `json:"reference"`
		Name         string `json:"name"`
		CurrentStock string `json:"current_stock"`
		ImageURL     string `json:"image_url"`
		UpdatedAt    string `json:"updated_at"`
	} `json:"product"`
}

func e2ePostProduct(t *testing.T, router http.Handler, fixture fixtureParents, _, name, _ string) struct {
	ID                            int64
	Reference, Name, CurrentStock string
	ImageURL                      string
} {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"category_id":"%d","subcategory_id":"%d","price_cents":450,"unit":"PIECE","tax_category_id":"%d","minimum_stock":"0","active":true}`,
		name, fixture.categoryID, fixture.subcategoryID, fixture.taxCategoryID)
	response := e2eRequest(t, router, http.MethodPost, "/admin/products", body, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("POST status=%d body=%s", response.Code, response.Body.String())
	}
	var decoded e2eProductResponse
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal("réponse POST illisible")
	}
	var id int64
	if _, err := fmt.Sscan(decoded.Product.ID, &id); err != nil {
		t.Fatal("ID POST invalide")
	}
	return struct {
		ID                            int64
		Reference, Name, CurrentStock string
		ImageURL                      string
	}{id, decoded.Product.Reference, decoded.Product.Name, decoded.Product.CurrentStock, "/admin/products/" + fmt.Sprint(id) + "/image"}
}

func e2eReadImage(t *testing.T, router http.Handler, productID int64) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/admin/products/"+fmt.Sprint(productID)+"/image", nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func e2eRequest(t *testing.T, router http.Handler, method, path, body string, mutation bool) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if mutation {
		request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func e2eImageRequest(t *testing.T, router http.Handler, method string, productID int64, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	request := httptest.NewRequest(method, "/admin/products/"+fmt.Sprint(productID)+"/image", nil)
	if method == http.MethodPut {
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		request = httptest.NewRequest(method, "/admin/products/"+fmt.Sprint(productID)+"/image", &body)
		request.Header.Set("Content-Type", writer.FormDataContentType())
	}
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
