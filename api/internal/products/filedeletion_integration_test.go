package products_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/filedeletion"
	apihttp "foodshop/api/internal/http"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestFileDeletionWorkerHTTPIntegration(t *testing.T) {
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
	lock, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_lock(450009)"); err != nil {
		t.Fatal(err)
	}
	defer lock.Exec(context.Background(), "SELECT pg_advisory_unlock(450009)")

	cleanupFixtures(t, ctx, pool)
	t.Cleanup(func() { cleanupFixtures(t, context.Background(), pool) })
	fixture := createFixtureParents(t, ctx, pool)
	categoryRepository := categories.NewRepository(pool)
	subcategoryRepository := subcategories.NewRepository(pool)
	productRepository := products.NewRepository(pool)
	storageRoot := t.TempDir()
	imageStore, err := storage.NewLocalImageStore(storageRoot)
	if err != nil {
		t.Fatal(err)
	}
	productHandler := products.NewHandler(products.NewProductService(productRepository, categoryRepository, subcategoryRepository, imageStore))
	cookie := auth.CookieConfig{LocalHTTP: true}
	validator := e2eProductValidator{identity: sessions.Identity{UserID: fixture.userID, Role: "ADMIN"}}
	router := apihttp.NewRouter(auth.NewHandler(nil, nil, cookie), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		productHandler, promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cookie), auth.RequireMutationAuthentication(validator, cookie))
	worker := filedeletion.NewWorker(filedeletion.NewRepository(pool), imageStore, nil)
	var cleanupKeys []string
	t.Cleanup(func() {
		for _, key := range cleanupKeys {
			_, _ = pool.Exec(context.Background(), "DELETE FROM file_deletion_outbox WHERE storage_key=$1", key)
		}
	})

	product := e2ePostProduct(t, router, fixture, "E2E45I-WORKER-REPLACE", "Worker Replace", "0")
	imageA := encodedImage(t, "jpeg")
	if response := e2eImageRequest(t, router, http.MethodPut, product.ID, "a.jpg", imageA); response.Code != http.StatusOK {
		t.Fatal("PUT image A refusé")
	}
	keyA := productImageKey(t, ctx, pool, product.ID)
	cleanupKeys = append(cleanupKeys, keyA)
	imageB := encodedImage(t, "png")
	if response := e2eImageRequest(t, router, http.MethodPut, product.ID, "b.png", imageB); response.Code != http.StatusOK {
		t.Fatal("PUT image B refusé")
	}
	keyB := productImageKey(t, ctx, pool, product.ID)
	cleanupKeys = append(cleanupKeys, keyB)
	thumbnailA, _ := storage.ProductThumbnailKey(keyA)
	thumbnailB, _ := storage.ProductThumbnailKey(keyB)
	forceOutboxFirst(t, ctx, pool, keyA, -4500103)
	assertFileExists(t, storageRoot, keyA, true)
	assertFileExists(t, storageRoot, thumbnailA, true)
	assertFileExists(t, storageRoot, keyB, true)
	assertFileExists(t, storageRoot, thumbnailB, true)
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatal("worker remplacement en échec")
	}
	assertFileExists(t, storageRoot, keyA, false)
	assertFileExists(t, storageRoot, thumbnailA, false)
	assertFileExists(t, storageRoot, keyB, true)
	assertFileExists(t, storageRoot, thumbnailB, true)
	assertOutboxProcessed(t, ctx, pool, keyA)
	response := e2eReadImage(t, router, product.ID)
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), imageB) {
		t.Fatal("nouvelle image non préservée")
	}

	if response = e2eImageRequest(t, router, http.MethodDelete, product.ID, "", nil); response.Code != http.StatusNoContent {
		t.Fatal("DELETE image refusé")
	}
	forceOutboxFirst(t, ctx, pool, keyB, -4500102)
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatal("worker DELETE image en échec")
	}
	assertFileExists(t, storageRoot, keyB, false)
	assertFileExists(t, storageRoot, thumbnailB, false)
	assertOutboxProcessed(t, ctx, pool, keyB)
	response = e2eReadImage(t, router, product.ID)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" || bytes.Equal(response.Body.Bytes(), imageB) {
		t.Fatal("placeholder absent après worker")
	}

	deleted := e2ePostProduct(t, router, fixture, "E2E45I-WORKER-DELETE", "Worker Delete", "2")
	if response = e2eImageRequest(t, router, http.MethodPut, deleted.ID, "delete.jpg", imageA); response.Code != http.StatusOK {
		t.Fatal("image produit à supprimer refusée")
	}
	deletedKey := productImageKey(t, ctx, pool, deleted.ID)
	deletedThumbnail, _ := storage.ProductThumbnailKey(deletedKey)
	cleanupKeys = append(cleanupKeys, deletedKey)
	assertFileExists(t, storageRoot, deletedThumbnail, true)
	if response = e2eRequest(t, router, http.MethodDelete, "/admin/products/"+fmt.Sprint(deleted.ID), "", true); response.Code != http.StatusNoContent {
		t.Fatal("DELETE produit refusé")
	}
	forceOutboxFirst(t, ctx, pool, deletedKey, -4500101)
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatal("worker DELETE produit en échec")
	}
	assertFileExists(t, storageRoot, deletedKey, false)
	assertFileExists(t, storageRoot, deletedThumbnail, false)
	assertOutboxProcessed(t, ctx, pool, deletedKey)
	assertCount(t, ctx, pool, "SELECT COUNT(*) FROM stock_movements WHERE product_reference=$1 AND product_id IS NULL", int64Arg(deleted.Reference), 0)
}

func productImageKey(t *testing.T, ctx context.Context, pool *pgxpool.Pool, productID int64) string {
	t.Helper()
	var key string
	if err := pool.QueryRow(ctx, "SELECT image_path FROM products WHERE id=$1", productID).Scan(&key); err != nil {
		t.Fatal("lecture clé image impossible")
	}
	return key
}

func forceOutboxFirst(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string, id int64) {
	t.Helper()
	if _, err := pool.Exec(ctx, "UPDATE file_deletion_outbox SET id=$2,next_attempt_at=NOW() WHERE storage_key=$1 AND processed_at IS NULL", key, id); err != nil {
		t.Fatal("priorisation fixture Outbox impossible")
	}
}

func assertFileExists(t *testing.T, root, key string, want bool) {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(key)))
	if (err == nil) != want || (err != nil && want) || (err != nil && !os.IsNotExist(err)) {
		t.Fatalf("existence fichier %q incorrecte : %v", key, err)
	}
}

func assertOutboxProcessed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string) {
	t.Helper()
	var processed bool
	if err := pool.QueryRow(ctx, "SELECT processed_at IS NOT NULL FROM file_deletion_outbox WHERE storage_key=$1", key).Scan(&processed); err != nil || !processed {
		t.Fatal("tâche Outbox non terminée")
	}
}
