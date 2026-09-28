package products_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/products"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// Les deux ordres de concurrence Product/Promotion vérifient que leur verrou Product commun empêche
// de publier un prix normal incompatible avec la promotion configurée.
func TestRepositoryUpdateProtectsConfiguredPromotion(t *testing.T) {
	pool, ctx := productPromotionPool(t)
	cleanupFixtures(t, ctx, pool)
	t.Cleanup(func() { cleanupFixtures(t, context.Background(), pool) })
	fixture := createFixtureParents(t, ctx, pool)
	repository := products.NewRepository(pool)

	noPromotion := createProduct(t, ctx, repository, productPromotionCreateParams(fixture, "E2E45I-46G-NONE"))
	if updated, err := repository.Update(ctx, noPromotion.ID, productPromotionUpdateParams(fixture, 900, "No promotion")); err != nil || updated.PriceCents != 900 {
		t.Fatal("baisse sans promotion refusée")
	}

	for _, price := range []int32{1200, 900, 801} {
		item := createProduct(t, ctx, repository, productPromotionCreateParams(fixture, "E2E45I-46G-VALID-"+fmt.Sprint(price)))
		insertProductPromotion(t, ctx, pool, item.ID, 800, true)
		updated, err := repository.Update(ctx, item.ID, productPromotionUpdateParams(fixture, price, "Accepted"))
		if err != nil || updated.PriceCents != price {
			t.Fatalf("prix valide %d refusé: %v", price, err)
		}
		assertProductPromotionState(t, ctx, pool, item.ID, price, 800, true)
	}

	for _, price := range []int32{800, 700} {
		item := createProduct(t, ctx, repository, productPromotionCreateParams(fixture, "E2E45I-46G-CONFLICT-"+fmt.Sprint(price)))
		insertProductPromotion(t, ctx, pool, item.ID, 800, false)
		if _, err := repository.Update(ctx, item.ID, productPromotionUpdateParams(fixture, price, "Rejected")); !errors.Is(err, products.ErrProductPricePromotionConflict) {
			t.Fatalf("conflit prix %d non classé: %v", price, err)
		}
		assertProductPromotionState(t, ctx, pool, item.ID, 1000, 800, false)
	}

	same := createProduct(t, ctx, repository, productPromotionCreateParams(fixture, "E2E45I-46G-SAME"))
	insertProductPromotion(t, ctx, pool, same.ID, 800, false)
	updated, err := repository.Update(ctx, same.ID, productPromotionUpdateParams(fixture, 1000, "Same price changed name"))
	if err != nil || updated.Name != "Same price changed name" {
		t.Fatal("mise à jour hors prix refusée")
	}
	assertProductPromotionState(t, ctx, pool, same.ID, 1000, 800, false)
}

func TestRepositoryUpdateSerializesWithPromotionCreation(t *testing.T) {
	pool, ctx := productPromotionPool(t)
	cleanupFixtures(t, ctx, pool)
	t.Cleanup(func() { cleanupFixtures(t, context.Background(), pool) })
	fixture := createFixtureParents(t, ctx, pool)
	item := createProduct(t, ctx, products.NewRepository(pool), productPromotionCreateParams(fixture, "E2E45I-46G-CONCURRENT"))

	connA, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connA.Release()
	txA, err := connA.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer txA.Rollback(context.Background())
	var lockedPrice int32
	if err = txA.QueryRow(ctx, "SELECT price_cents FROM products WHERE id=$1 FOR UPDATE", item.ID).Scan(&lockedPrice); err != nil || lockedPrice != 1000 {
		t.Fatal("verrou Product A impossible")
	}
	if _, err = txA.Exec(ctx, `INSERT INTO product_promotions
		(product_id,promotional_price_cents,active) VALUES ($1,800,TRUE)`, item.ID); err != nil {
		t.Fatal("création Promotion A impossible")
	}

	connB, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connB.Release()
	var backendPID int32
	if err = connB.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&backendPID); err != nil {
		t.Fatal(err)
	}
	testCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, updateErr := products.NewRepository(connB).Update(testCtx, item.ID, productPromotionUpdateParams(fixture, 700, "Concurrent"))
		result <- updateErr
	}()

	for {
		var waiting bool
		if err = pool.QueryRow(testCtx, `SELECT EXISTS (
			SELECT 1 FROM pg_stat_activity
			WHERE pid=$1 AND wait_event_type='Lock'
		)`, backendPID).Scan(&waiting); err != nil {
			t.Fatal("observation du verrou impossible")
		}
		if waiting {
			break
		}
		select {
		case updateErr := <-result:
			t.Fatalf("Update B n'a pas attendu le verrou: %v", updateErr)
		case <-testCtx.Done():
			t.Fatal("Update B non observé en attente du verrou")
		default:
			runtime.Gosched()
		}
	}
	if err = txA.Commit(ctx); err != nil {
		t.Fatal("commit A impossible")
	}
	select {
	case updateErr := <-result:
		if !errors.Is(updateErr, products.ErrProductPricePromotionConflict) {
			t.Fatalf("Update concurrent mal classé: %v", updateErr)
		}
	case <-testCtx.Done():
		t.Fatal("Update concurrent bloqué après commit A")
	}
	assertProductPromotionState(t, ctx, pool, item.ID, 1000, 800, true)
}

func productPromotionPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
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
	return pool, ctx
}

func productPromotionCreateParams(f fixtureParents, reference string) products.CreateParams {
	params := f.params(reference, reference, "0", true)
	params.PriceCents = 1000
	return params
}

func productPromotionUpdateParams(f fixtureParents, price int32, name string) products.UpdateParams {
	return products.UpdateParams{Name: name, CategoryID: f.categoryID, SubcategoryID: f.subcategoryID,
		PriceCents: price, Unit: "PIECE", TaxCategoryID: f.taxCategoryID, MinimumStock: "0", Active: true}
}

func insertProductPromotion(t *testing.T, ctx context.Context, pool *pgxpool.Pool, productID int64, price int32, active bool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO product_promotions
		(product_id,promotional_price_cents,active) VALUES ($1,$2,$3)`, productID, price, active); err != nil {
		t.Fatal(err)
	}
}

func assertProductPromotionState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, productID int64, normalPrice, promotionPrice int32, active bool) {
	t.Helper()
	var gotNormal, gotPromotion int32
	var gotActive bool
	if err := pool.QueryRow(ctx, `SELECT p.price_cents, pp.promotional_price_cents, pp.active
		FROM products p JOIN product_promotions pp ON pp.product_id=p.id WHERE p.id=$1`, productID).
		Scan(&gotNormal, &gotPromotion, &gotActive); err != nil || gotNormal != normalPrice || gotPromotion != promotionPrice || gotActive != active {
		t.Fatalf("état Product/Promotion incorrect: normal=%d promotion=%d active=%v err=%v", gotNormal, gotPromotion, gotActive, err)
	}
}
