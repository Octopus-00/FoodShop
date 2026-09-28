package orders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type catalogIntegrationFixture struct {
	pool                 *pgxpool.Pool
	categoryID           int64
	subcategoryID        int64
	companyCategoryID    int64
	companySubcategoryID int64
	activeTaxID          int64
	inactiveTaxID        int64
	productID            int64
	inactiveProductID    int64
	inactiveTaxProduct   int64
	zeroStockProduct     int64
	missingStockProduct  int64
}

// La base réelle permet de vérifier l'ordre des verrous Product/Tax/Promotion/Stock et que les
// snapshots lus pour le pricing restent cohérents jusqu'au commit.
func TestCatalogRepositoryPostgreSQL(t *testing.T) {
	fixture := newCatalogIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(fixture.pool)
	var products []LockedProduct
	var stocks []LockedStock
	err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		var err error
		products, err = store.LockProducts(ctx, catalogaudience.Individual, []int64{
			fixture.inactiveTaxProduct,
			fixture.productID,
			fixture.inactiveProductID,
			fixture.zeroStockProduct,
		})
		if err != nil {
			return err
		}
		stocks, err = store.LockStocks(ctx, []int64{fixture.productID, fixture.zeroStockProduct})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[int64]LockedProduct, len(products))
	for _, product := range products {
		byID[product.ID] = product
	}
	if !byID[fixture.productID].Active || byID[fixture.productID].Promotion == nil {
		t.Fatalf("Product/Promotion actifs incorrects: %+v", byID[fixture.productID])
	}
	if byID[fixture.inactiveProductID].Active {
		t.Fatal("Product inactif masqué")
	}
	if byID[fixture.inactiveTaxProduct].TaxCategoryActive || byID[fixture.inactiveTaxProduct].VATRate.PostgreSQLString() != "2.60" {
		t.Fatalf("Tax Category inactive mal chargée: %+v", byID[fixture.inactiveTaxProduct])
	}
	price := promotions.EffectivePrice(
		int32(byID[fixture.productID].NormalPrice),
		byID[fixture.productID].Active,
		byID[fixture.productID].Promotion,
		time.Now(),
	)
	if !price.PromotionApplied || price.PriceCents != 900 {
		t.Fatalf("données incompatibles avec EffectivePrice: %+v", price)
	}
	if len(stocks) != 2 || stocks[0].Available != 5000 || stocks[1].Available != 0 {
		t.Fatalf("stocks positif/zéro incorrects: %+v", stocks)
	}

	err = transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		_, err := store.LockStocks(ctx, []int64{fixture.missingStockProduct})
		return err
	})
	if missing, ok := err.(StockNotFoundError); !ok || missing.ProductID != fixture.missingStockProduct {
		t.Fatalf("Stock absent mal distingué: %v", err)
	}
}

func TestCatalogRepositoryAudienceIsolationPostgreSQL(t *testing.T) {
	fixture := newCatalogIntegrationFixture(t)
	ctx := context.Background()
	tx, err := fixture.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	store := &TransactionStore{db: tx}

	if _, err := tx.Exec(ctx, `UPDATE catalog_product_publications SET price_cents=1000 WHERE product_id=$1 AND customer_type='COMPANY'`, fixture.productID); err != nil {
		t.Fatal(err)
	}
	individual, err := store.LockProducts(ctx, catalogaudience.Individual, []int64{fixture.productID})
	if err != nil || len(individual) != 1 || individual[0].NormalPrice != 1200 || individual[0].Promotion == nil {
		t.Fatalf("Individual=%+v err=%v", individual, err)
	}
	company, err := store.LockProducts(ctx, catalogaudience.Company, []int64{fixture.productID})
	if err != nil || len(company) != 1 || company[0].NormalPrice != 1000 || company[0].Promotion == nil {
		t.Fatalf("Company=%+v err=%v", company, err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM catalog_product_publications WHERE product_id=$1 AND customer_type='COMPANY'`, fixture.zeroStockProduct); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LockProducts(ctx, catalogaudience.Company, []int64{fixture.zeroStockProduct}); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("Individual-only accepted by Company: %v", err)
	}
	if _, err := store.LockProducts(ctx, catalogaudience.Individual, []int64{fixture.zeroStockProduct}); err != nil {
		t.Fatalf("Individual publication rejected: %v", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM catalog_product_publications WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, fixture.missingStockProduct); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LockProducts(ctx, catalogaudience.Individual, []int64{fixture.missingStockProduct}); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("Company-only accepted by Individual: %v", err)
	}
	if _, err := store.LockProducts(ctx, catalogaudience.Company, []int64{fixture.missingStockProduct}); err != nil {
		t.Fatalf("Company publication rejected: %v", err)
	}
}

func TestCatalogRepositoryLocksPostgreSQLState(t *testing.T) {
	fixture := newCatalogIntegrationFixture(t)
	ctx := context.Background()

	t.Run("product update", func(t *testing.T) {
		assertCatalogUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.LockProducts(ctx, catalogaudience.Individual, []int64{fixture.productID})
			return err
		}, `UPDATE products SET name='Produit concurrent' WHERE id=$1`, fixture.productID)
	})

	t.Run("promotion update", func(t *testing.T) {
		assertCatalogUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.LockProducts(ctx, catalogaudience.Individual, []int64{fixture.productID})
			return err
		}, `UPDATE product_promotions SET active=FALSE WHERE product_id=$1`, fixture.productID)
		mustCustomerExec(t, fixture.pool, `UPDATE product_promotions SET active=TRUE WHERE product_id=$1`, fixture.productID)
	})

	t.Run("stock update", func(t *testing.T) {
		assertCatalogUpdateWaits(t, fixture.pool, func(store *TransactionStore) error {
			_, err := store.LockStocks(ctx, []int64{fixture.productID})
			return err
		}, `UPDATE stocks SET quantity=4.000 WHERE product_id=$1`, fixture.productID)
	})
}

func newCatalogIntegrationFixture(t *testing.T) catalogIntegrationFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Shared(t, "orders", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	t.Cleanup(pool.Close)
	stamp := time.Now().UnixNano()
	fixture := catalogIntegrationFixture{pool: pool}
	mustScanCatalog(t, pool, `INSERT INTO categories(name) VALUES ($1) RETURNING id`, &fixture.categoryID, fmt.Sprintf("47D6 Category %d", stamp))
	mustScanCatalog(t, pool, `INSERT INTO subcategories(category_id,name) VALUES ($1,$2) RETURNING id`, &fixture.subcategoryID, fixture.categoryID, fmt.Sprintf("47D6 Subcategory %d", stamp))
	mustScanCatalog(t, pool, `INSERT INTO categories(customer_type,name) VALUES ('COMPANY',$1) RETURNING id`, &fixture.companyCategoryID, fmt.Sprintf("47D6 Company Category %d", stamp))
	mustScanCatalog(t, pool, `INSERT INTO subcategories(customer_type,category_id,name) VALUES ('COMPANY',$1,$2) RETURNING id`, &fixture.companySubcategoryID, fixture.companyCategoryID, fmt.Sprintf("47D6 Company Subcategory %d", stamp))
	mustScanCatalog(t, pool, `INSERT INTO tax_categories(name,rate,active) VALUES ($1,8.10,TRUE) RETURNING id`, &fixture.activeTaxID, fmt.Sprintf("47D6 Tax Active %d", stamp))
	mustScanCatalog(t, pool, `INSERT INTO tax_categories(name,rate,active) VALUES ($1,2.60,FALSE) RETURNING id`, &fixture.inactiveTaxID, fmt.Sprintf("47D6 Tax Inactive %d", stamp))

	insertProduct := func(label string, taxID int64, active bool) int64 {
		var id int64
		mustScanCatalog(t, pool, `INSERT INTO products
            (reference,name,category_id,subcategory_id,price_cents,unit,weight_kg,tax_category_id,minimum_stock,active)
            VALUES ($1,$2,$3,$4,1200,'KG',1.000,$5,0,$6) RETURNING id`, &id,
			fmt.Sprintf("47D6-%d-%s", stamp, label), "Produit "+label,
			fixture.categoryID, fixture.subcategoryID, taxID, active)
		return id
	}
	fixture.productID = insertProduct("active", fixture.activeTaxID, true)
	fixture.inactiveProductID = insertProduct("inactive", fixture.activeTaxID, false)
	fixture.inactiveTaxProduct = insertProduct("inactive-tax", fixture.inactiveTaxID, true)
	fixture.zeroStockProduct = insertProduct("zero", fixture.activeTaxID, true)
	fixture.missingStockProduct = insertProduct("no-stock", fixture.activeTaxID, true)
	mustCustomerExec(t, pool, `INSERT INTO catalog_product_publications
        (product_id,customer_type,category_id,subcategory_id,price_cents,active)
    SELECT id,'COMPANY',$1,$2,price_cents,active FROM products WHERE id=ANY($3)`,
		fixture.companyCategoryID, fixture.companySubcategoryID, []int64{fixture.productID, fixture.inactiveProductID, fixture.inactiveTaxProduct, fixture.zeroStockProduct, fixture.missingStockProduct})
	mustCustomerExec(t, pool, `INSERT INTO stocks(product_id,quantity) VALUES ($1,5.000),($2,0.000),($3,1.000),($4,1.000)`,
		fixture.productID, fixture.zeroStockProduct, fixture.inactiveProductID, fixture.inactiveTaxProduct)
	mustCustomerExec(t, pool, `INSERT INTO product_promotions(product_id,promotional_price_cents,active) VALUES ($1,900,TRUE)`, fixture.productID)
	mustCustomerExec(t, pool, `INSERT INTO catalog_product_promotions(publication_id,promotional_price_cents,active)
        SELECT id,900,TRUE FROM catalog_product_publications WHERE product_id=$1 AND customer_type='COMPANY'`, fixture.productID)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM products WHERE id=ANY($1)`, []int64{
			fixture.productID, fixture.inactiveProductID, fixture.inactiveTaxProduct,
			fixture.zeroStockProduct, fixture.missingStockProduct,
		})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM subcategories WHERE id=$1`, fixture.subcategoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM subcategories WHERE id=$1`, fixture.companySubcategoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM categories WHERE id=$1`, fixture.categoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM categories WHERE id=$1`, fixture.companyCategoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_categories WHERE id=ANY($1)`, []int64{fixture.activeTaxID, fixture.inactiveTaxID})
	})
	return fixture
}

func mustScanCatalog(t *testing.T, db *pgxpool.Pool, sql string, destination any, args ...any) {
	t.Helper()
	if err := db.QueryRow(context.Background(), sql, args...).Scan(destination); err != nil {
		t.Fatal(err)
	}
}

func assertCatalogUpdateWaits(
	t *testing.T,
	pool *pgxpool.Pool,
	lock func(*TransactionStore) error,
	updateSQL string,
	args ...any,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	locked := make(chan struct{})
	release := make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- NewTransactor(pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			if err := lock(store); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-lockDone:
		t.Fatalf("verrouillage terminé prématurément: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	updateDone := make(chan error, 1)
	go func() {
		_, err := pool.Exec(ctx, updateSQL, args...)
		updateDone <- err
	}()
	select {
	case err := <-updateDone:
		close(release)
		t.Fatalf("UPDATE concurrent non bloqué: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	if err := <-lockDone; err != nil {
		t.Fatal(err)
	}
	if err := <-updateDone; err != nil {
		t.Fatal(err)
	}
}
