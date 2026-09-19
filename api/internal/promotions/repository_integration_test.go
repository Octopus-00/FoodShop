package promotions_test

import (
	"context"
	"errors"
	"os"
	"reflect"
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

func TestRepositoryPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "promotions", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion à foodshop impossible")
	}
	t.Cleanup(pool.Close)
	cleanup(t, ctx, pool)
	t.Cleanup(func() { cleanup(t, context.Background(), pool) })

	categoryID, subcategoryID, taxID := createParents(t, ctx, pool)
	activeProduct := createProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46C-ACTIVE", true)
	inactiveProduct := createProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46C-INACTIVE", false)
	cascadeProduct := createProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46C-CASCADE", true)
	repository := promotions.NewRepository(pool)

	t.Run("published products without promotions support search and pagination", func(t *testing.T) {
		first := createProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46C-PAGE-A", true)
		second := createProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46C-PAGE-B", true)
		pageOne, err := repository.ListAdminForAudience(ctx, promotions.AdminListInput{Audience: catalogaudience.Individual, Page: 1, Limit: 1, Search: "E2E46C-PAGE", Now: time.Now()})
		if err != nil || pageOne.Total != 2 || len(pageOne.Items) != 1 || pageOne.Items[0].Promotion != nil {
			t.Fatalf("page 1 incorrecte: %+v err=%v", pageOne, err)
		}
		pageTwo, err := repository.ListAdminForAudience(ctx, promotions.AdminListInput{Audience: catalogaudience.Individual, Page: 2, Limit: 1, Search: "E2E46C-PAGE", Now: time.Now()})
		if err != nil || pageTwo.Total != 2 || len(pageTwo.Items) != 1 || pageTwo.Items[0].Promotion != nil ||
			pageTwo.Items[0].ProductID == pageOne.Items[0].ProductID ||
			(pageTwo.Items[0].ProductID != first && pageTwo.Items[0].ProductID != second) {
			t.Fatalf("page 2 incorrecte: %+v err=%v", pageTwo, err)
		}
	})

	t.Run("audience promotions remain isolated", func(t *testing.T) {
		audienceProduct := createProduct(t, ctx, pool, categoryID, subcategoryID, taxID, "E2E46C-AUDIENCE", true)
		var companyCategoryID, companySubcategoryID int64
		if err := pool.QueryRow(ctx, "INSERT INTO categories(name,customer_type) VALUES ('E2E46C Company Category','COMPANY') RETURNING id").Scan(&companyCategoryID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, "INSERT INTO subcategories(category_id,name,customer_type) VALUES ($1,'E2E46C Company Subcategory','COMPANY') RETURNING id", companyCategoryID).Scan(&companySubcategoryID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
VALUES($1,'COMPANY',$2,$3,1500,TRUE)`, audienceProduct, companyCategoryID, companySubcategoryID); err != nil {
			t.Fatal(err)
		}
		withoutPromotion, err := repository.ListAdminForAudience(ctx, promotions.AdminListInput{Audience: catalogaudience.Company, Page: 1, Limit: 1, Search: "E2E46C-AUDIENCE", Now: time.Now()})
		if err != nil || withoutPromotion.Total != 1 || len(withoutPromotion.Items) != 1 || withoutPromotion.Items[0].Promotion != nil ||
			withoutPromotion.Items[0].Status != promotions.PromotionStatusNone || withoutPromotion.Items[0].CategoryName != "E2E46C Company Category" ||
			withoutPromotion.Items[0].SubcategoryName != "E2E46C Company Subcategory" || withoutPromotion.Items[0].NormalPriceCents != 1500 {
			t.Fatalf("publication sans promotion absente ou incorrecte: %+v err=%v", withoutPromotion, err)
		}
		individual, err := repository.CreateAdminForAudience(ctx, promotions.AdminCreateInput{Audience: catalogaudience.Individual, ProductID: audienceProduct, PromotionalPriceCents: 800, Active: true})
		if err != nil {
			t.Fatalf("promotion Individual: %v", err)
		}
		company, err := repository.CreateAdminForAudience(ctx, promotions.AdminCreateInput{Audience: catalogaudience.Company, ProductID: audienceProduct, PromotionalPriceCents: 1200, Active: true})
		if err != nil || company.PromotionalPriceCents != 1200 || individual.PromotionalPriceCents != 800 {
			t.Fatalf("promotion Company: %+v err=%v", company, err)
		}
		individualPage, err := repository.ListAdminForAudience(ctx, promotions.AdminListInput{Audience: catalogaudience.Individual, Page: 1, Limit: 40, Search: "E2E46C-AUDIENCE", Now: time.Now()})
		if err != nil || individualPage.Total != 1 || individualPage.Items[0].Promotion == nil || individualPage.Items[0].Promotion.ID != individual.ID {
			t.Fatalf("liste Individual incorrecte: %+v err=%v", individualPage, err)
		}
		companyPage, err := repository.ListAdminForAudience(ctx, promotions.AdminListInput{Audience: catalogaudience.Company, Page: 1, Limit: 40, Search: "E2E46C-AUDIENCE", Now: time.Now()})
		if err != nil || companyPage.Total != 1 || companyPage.Items[0].Promotion == nil || companyPage.Items[0].Promotion.ID != company.ID {
			t.Fatalf("liste Company incorrecte: %+v err=%v", companyPage, err)
		}
		if _, err = pool.Exec(ctx, `UPDATE catalog_product_publications SET active=FALSE WHERE product_id=$1 AND customer_type='COMPANY'`, audienceProduct); err != nil {
			t.Fatal(err)
		}
		inactivePublicationPage, err := repository.ListAdminForAudience(ctx, promotions.AdminListInput{Audience: catalogaudience.Company, Page: 1, Limit: 40, Search: "E2E46C-AUDIENCE", Now: time.Now()})
		if err != nil || inactivePublicationPage.Total != 1 {
			t.Fatalf("publication inactive exclue: %+v err=%v", inactivePublicationPage, err)
		}
		if err := repository.DisableAdminForAudience(ctx, catalogaudience.Company, individual.ID); !errors.Is(err, promotions.ErrPromotionNotFound) {
			t.Fatalf("désactivation cross-audience non refusée: %v", err)
		}
	})

	if _, err := repository.GetByProductID(ctx, activeProduct); !errors.Is(err, promotions.ErrPromotionNotFound) {
		t.Fatal("promotion absente incorrectement classée")
	}
	start := time.Date(2026, 9, 10, 6, 0, 0, 123456000, time.UTC)
	end := start.Add(2 * time.Hour)
	created, err := repository.Upsert(ctx, activeProduct, 800, nil, &start, &end, true)
	if err != nil || created.ID <= 0 || created.ProductID != activeProduct || created.PromotionalPriceCents != 800 ||
		created.StartsAt == nil || !created.StartsAt.Equal(start) || created.EndsAt == nil || !created.EndsAt.Equal(end) ||
		!created.Active || created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatal("création PostgreSQL incorrecte")
	}
	read, err := repository.GetByProductID(ctx, activeProduct)
	if err != nil || !reflect.DeepEqual(read, created) {
		t.Fatal("lecture PostgreSQL incorrecte")
	}

	updated, err := repository.Upsert(ctx, activeProduct, 700, nil, nil, nil, false)
	if err != nil || updated.ID != created.ID || updated.CreatedAt != created.CreatedAt || updated.UpdatedAt.Before(created.UpdatedAt) ||
		updated.PromotionalPriceCents != 700 || updated.StartsAt != nil || updated.EndsAt != nil || updated.Active {
		t.Fatal("mise à jour PostgreSQL incorrecte")
	}

	for _, price := range []int32{1000, 1100} {
		if _, err := repository.Upsert(ctx, inactiveProduct, price, nil, nil, nil, true); !errors.Is(err, promotions.ErrPromotionPriceConflict) {
			t.Fatalf("conflit prix %d non mappé", price)
		}
	}
	for _, tc := range []struct {
		price      int32
		start, end *time.Time
	}{
		{price: 0},
		{price: 800, start: &end, end: &start},
	} {
		_, err := repository.Upsert(ctx, inactiveProduct, tc.price, nil, tc.start, tc.end, true)
		if err == nil || errors.Is(err, promotions.ErrPromotionPriceConflict) || errors.Is(err, promotions.ErrProductNotFound) {
			t.Fatal("CHECK technique incorrectement classé")
		}
	}
	inactivePromotion, err := repository.Upsert(ctx, inactiveProduct, 800, nil, nil, nil, true)
	if err != nil || !inactivePromotion.Active {
		t.Fatal("produit inactif refusé")
	}

	if err := repository.DeleteByProductID(ctx, activeProduct); err != nil {
		t.Fatal("suppression promotion impossible")
	}
	if err := repository.DeleteByProductID(ctx, activeProduct); err != nil {
		t.Fatal("suppression promotion non idempotente")
	}
	if _, err := repository.GetByProductID(ctx, activeProduct); !errors.Is(err, promotions.ErrPromotionNotFound) {
		t.Fatal("promotion supprimée encore lisible")
	}
	if err := repository.DeleteByProductID(ctx, int64(^uint64(0)>>1)); !errors.Is(err, promotions.ErrProductNotFound) {
		t.Fatal("produit absent Delete incorrect")
	}

	if _, err := repository.Upsert(ctx, cascadeProduct, 800, nil, nil, nil, false); err != nil {
		t.Fatal("préparation cascade impossible")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM products WHERE id=$1", cascadeProduct); err != nil {
		t.Fatal("suppression produit impossible")
	}
	if _, err := repository.GetByProductID(ctx, cascadeProduct); !errors.Is(err, promotions.ErrPromotionNotFound) {
		t.Fatal("cascade promotion absente")
	}
}

func createParents(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (int64, int64, int64) {
	t.Helper()
	var categoryID, subcategoryID, taxID int64
	if err := pool.QueryRow(ctx, "INSERT INTO categories(name) VALUES ('E2E46C Category') RETURNING id").Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO subcategories(category_id,name) VALUES ($1,'E2E46C Subcategory') RETURNING id", categoryID).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO tax_categories(name,rate) VALUES ('E2E46C Tax',8.20) RETURNING id").Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	return categoryID, subcategoryID, taxID
}

func createProduct(t *testing.T, ctx context.Context, pool *pgxpool.Pool, categoryID, subcategoryID, taxID int64, reference string, active bool) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO products
        (reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
        VALUES ($1,$1,$2,$3,1000,'PIECE',$4,0,$5) RETURNING id`,
		reference, categoryID, subcategoryID, taxID, active).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func cleanup(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, statement := range []string{
		"DELETE FROM products WHERE reference LIKE 'E2E46C-%'",
		"DELETE FROM subcategories WHERE name LIKE 'E2E46C%'",
		"DELETE FROM categories WHERE name LIKE 'E2E46C%'",
		"DELETE FROM tax_categories WHERE name='E2E46C Tax'",
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("cleanup E2E46C: %v", err)
		}
	}
}
