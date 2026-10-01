package migrations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/promotions"

	"github.com/jackc/pgx/v5"
)

func TestPromotionMinimumQuantityMigrationPreservesStandardsAndThresholds(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 71)
	fixture := newPromotionThresholdMigrationFixture(t, conn)

	// These rows use the pre-072 schema. The legacy trigger creates only the
	// INDIVIDUAL runtime promotion; the COMPANY row is independent.
	if _, err := conn.Exec(context.Background(), `INSERT INTO product_promotions
		(product_id,promotional_price_cents,starts_at,ends_at,active)
		VALUES($1,800,NULL,NULL,TRUE)`, fixture.historicalProductID); err != nil {
		t.Fatalf("create historical legacy promotion: %v", err)
	}
	if _, err := conn.Exec(context.Background(), `INSERT INTO catalog_product_promotions
		(publication_id,promotional_price_cents,starts_at,ends_at,active)
		VALUES($1,1200,NULL,NULL,TRUE)`, fixture.companyPublicationID); err != nil {
		t.Fatalf("create historical Company promotion: %v", err)
	}

	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 72))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 072: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	assertPromotionMinimumQuantitySchema(t, conn)
	assertPromotionMinimumQuantityHistory(t, conn, fixture)
	assertPromotionMinimumQuantitySync(t, conn, fixture)
	assertPromotionMinimumQuantityRepositories(t, conn, fixture)
	assertPromotionMinimumQuantityConstraints(t, conn, fixture)

	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='072_add_promotion_minimum_quantity'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 072 applications=%d err=%v", applied, err)
	}
}

type promotionThresholdMigrationFixture struct {
	historicalProductID          int64
	historicalIndividualPubID    int64
	companyProductID             int64
	companyIndividualPubID       int64
	companyPublicationID         int64
	repositoryLegacyProductID    int64
	repositoryCompanyProductID   int64
	repositoryCompanyPubID       int64
	invalidLegacyProductID       int64
	invalidLegacyIndividualPubID int64
}

func newPromotionThresholdMigrationFixture(t *testing.T, conn *pgx.Conn) promotionThresholdMigrationFixture {
	t.Helper()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	var taxID, individualCategoryID, individualSubcategoryID, companyCategoryID, companySubcategoryID int64
	if err := conn.QueryRow(ctx, `INSERT INTO tax_categories(name,rate)
		VALUES($1,8.10) RETURNING id`, fmt.Sprintf("E15 tax %d", stamp)).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO categories(name,active,customer_type)
		VALUES($1,TRUE,'INDIVIDUAL') RETURNING id`, fmt.Sprintf("E15 individual %d", stamp)).Scan(&individualCategoryID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,active,customer_type)
		VALUES($1,$2,TRUE,'INDIVIDUAL') RETURNING id`, individualCategoryID, fmt.Sprintf("E15 individual sub %d", stamp)).Scan(&individualSubcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO categories(name,active,customer_type)
		VALUES($1,TRUE,'COMPANY') RETURNING id`, fmt.Sprintf("E15 company %d", stamp)).Scan(&companyCategoryID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO subcategories(category_id,name,active,customer_type)
		VALUES($1,$2,TRUE,'COMPANY') RETURNING id`, companyCategoryID, fmt.Sprintf("E15 company sub %d", stamp)).Scan(&companySubcategoryID); err != nil {
		t.Fatal(err)
	}

	createProduct := func(reference string) (int64, int64) {
		t.Helper()
		var productID int64
		if err := conn.QueryRow(ctx, `INSERT INTO products
			(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
			VALUES($1,$1,$2,$3,2000,'PIECE',$4,0,TRUE) RETURNING id`,
			reference, individualCategoryID, individualSubcategoryID, taxID).Scan(&productID); err != nil {
			t.Fatal(err)
		}
		var publicationID int64
		if err := conn.QueryRow(ctx, `SELECT id FROM catalog_product_publications
			WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, productID).Scan(&publicationID); err != nil {
			t.Fatal(err)
		}
		return productID, publicationID
	}

	historicalProductID, historicalIndividualPubID := createProduct(fmt.Sprintf("E15-HIST-%d", stamp))
	companyProductID, companyIndividualPubID := createProduct(fmt.Sprintf("E15-COMPANY-%d", stamp))
	repositoryLegacyProductID, _ := createProduct(fmt.Sprintf("E15-REPO-LEGACY-%d", stamp))
	repositoryCompanyProductID, _ := createProduct(fmt.Sprintf("E15-REPO-COMPANY-%d", stamp))
	invalidLegacyProductID, invalidLegacyIndividualPubID := createProduct(fmt.Sprintf("E15-INVALID-%d", stamp))
	createCompanyPublication := func(productID int64) int64 {
		t.Helper()
		var publicationID int64
		if err := conn.QueryRow(ctx, `INSERT INTO catalog_product_publications
			(product_id,customer_type,category_id,subcategory_id,price_cents,active)
			VALUES($1,'COMPANY',$2,$3,2000,TRUE) RETURNING id`, productID, companyCategoryID, companySubcategoryID).
			Scan(&publicationID); err != nil {
			t.Fatal(err)
		}
		return publicationID
	}
	companyPublicationID := createCompanyPublication(companyProductID)
	repositoryCompanyPubID := createCompanyPublication(repositoryCompanyProductID)
	return promotionThresholdMigrationFixture{
		historicalProductID: historicalProductID, historicalIndividualPubID: historicalIndividualPubID,
		companyProductID: companyProductID, companyIndividualPubID: companyIndividualPubID,
		companyPublicationID:       companyPublicationID,
		repositoryLegacyProductID:  repositoryLegacyProductID,
		repositoryCompanyProductID: repositoryCompanyProductID, repositoryCompanyPubID: repositoryCompanyPubID,
		invalidLegacyProductID: invalidLegacyProductID, invalidLegacyIndividualPubID: invalidLegacyIndividualPubID,
	}
}

func assertPromotionMinimumQuantitySchema(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	for _, table := range []string{"product_promotions", "catalog_product_promotions"} {
		var dataType, nullable string
		if err := conn.QueryRow(ctx, `SELECT data_type,is_nullable FROM information_schema.columns
			WHERE table_schema='public' AND table_name=$1 AND column_name='minimum_quantity'`, table).
			Scan(&dataType, &nullable); err != nil || dataType != "integer" || nullable != "YES" {
			t.Fatalf("%s.minimum_quantity type=%q nullable=%q err=%v", table, dataType, nullable, err)
		}
		var indexes int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes
			WHERE schemaname='public' AND tablename=$1 AND indexdef ILIKE '%minimum_quantity%'`, table).Scan(&indexes); err != nil || indexes != 0 {
			t.Fatalf("%s unnecessary minimum_quantity indexes=%d err=%v", table, indexes, err)
		}
	}
}

func assertPromotionMinimumQuantityHistory(t *testing.T, conn *pgx.Conn, fixture promotionThresholdMigrationFixture) {
	t.Helper()
	ctx := context.Background()
	for _, item := range []struct {
		label, query string
		id           int64
	}{
		{"legacy", `SELECT minimum_quantity::text FROM product_promotions WHERE product_id=$1`, fixture.historicalProductID},
		{"individual", `SELECT minimum_quantity::text FROM catalog_product_promotions WHERE publication_id=$1`, fixture.historicalIndividualPubID},
		{"company", `SELECT minimum_quantity::text FROM catalog_product_promotions WHERE publication_id=$1`, fixture.companyPublicationID},
	} {
		var minimum *string
		if err := conn.QueryRow(ctx, item.query, item.id).Scan(&minimum); err != nil || minimum != nil {
			t.Fatalf("historical %s minimum_quantity=%v err=%v", item.label, minimum, err)
		}
	}
}

func assertPromotionMinimumQuantitySync(t *testing.T, conn *pgx.Conn, fixture promotionThresholdMigrationFixture) {
	t.Helper()
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `INSERT INTO product_promotions
		(product_id,promotional_price_cents,minimum_quantity,starts_at,ends_at,active)
		VALUES($1,900,1,NULL,NULL,TRUE)`, fixture.companyProductID); err != nil {
		t.Fatalf("insert minimum 1 legacy promotion: %v", err)
	}
	assertPromotionMinimum(t, conn, "product_promotions", "product_id", fixture.companyProductID, "1")
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.companyIndividualPubID, "1")

	if _, err := conn.Exec(ctx, `UPDATE product_promotions SET minimum_quantity=NULL WHERE product_id=$1`, fixture.companyProductID); err != nil {
		t.Fatalf("sync 1 to NULL: %v", err)
	}
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.companyIndividualPubID, "")

	if _, err := conn.Exec(ctx, `UPDATE product_promotions SET minimum_quantity=3 WHERE product_id=$1`, fixture.companyProductID); err != nil {
		t.Fatalf("sync NULL to 3: %v", err)
	}
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.companyIndividualPubID, "3")

	if _, err := conn.Exec(ctx, `UPDATE product_promotions SET minimum_quantity=NULL WHERE product_id=$1`, fixture.companyProductID); err != nil {
		t.Fatalf("sync 3 to NULL: %v", err)
	}
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.companyIndividualPubID, "")

	// The legacy bridge must never overwrite the independently managed Company promotion.
	if _, err := conn.Exec(ctx, `UPDATE catalog_product_promotions SET minimum_quantity=10
		WHERE publication_id=$1`, fixture.companyPublicationID); err != nil {
		t.Fatalf("store Company threshold: %v", err)
	}
	if _, err := conn.Exec(ctx, `UPDATE product_promotions SET minimum_quantity=3 WHERE product_id=$1`, fixture.companyProductID); err != nil {
		t.Fatalf("update legacy threshold: %v", err)
	}
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.companyIndividualPubID, "3")
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.companyPublicationID, "10")
}

func assertPromotionMinimumQuantityRepositories(t *testing.T, conn *pgx.Conn, fixture promotionThresholdMigrationFixture) {
	t.Helper()
	ctx := context.Background()
	repository := promotions.NewRepository(conn)
	three := int32(3)
	legacy, err := repository.Upsert(ctx, fixture.repositoryLegacyProductID, 800, &three, nil, nil, true)
	if err != nil || legacy.MinimumQuantity == nil || *legacy.MinimumQuantity != 3 {
		t.Fatalf("legacy Repository threshold=%v err=%v", legacy.MinimumQuantity, err)
	}
	read, err := repository.GetByProductID(ctx, fixture.repositoryLegacyProductID)
	if err != nil || read.MinimumQuantity == nil || *read.MinimumQuantity != 3 {
		t.Fatalf("legacy Repository read threshold=%v err=%v", read.MinimumQuantity, err)
	}

	one := int32(1)
	company, err := repository.CreateAdminForAudience(ctx, promotions.AdminCreateInput{
		Audience: catalogaudience.Company, ProductID: fixture.repositoryCompanyProductID,
		PromotionalPriceCents: 1200, MinimumQuantity: &one, Active: true,
	})
	if err != nil || company.MinimumQuantity == nil || *company.MinimumQuantity != 1 {
		t.Fatalf("Company Repository minimum 1=%v err=%v", company.MinimumQuantity, err)
	}
	ten := int32(10)
	company, err = repository.UpdateAdminForAudience(ctx, catalogaudience.Company, company.ID, promotions.AdminUpdateInput{
		Audience: catalogaudience.Company, PromotionalPriceCents: 1100, MinimumQuantity: &ten, Active: true,
	})
	if err != nil || company.MinimumQuantity == nil || *company.MinimumQuantity != 10 {
		t.Fatalf("Company Repository minimum 10=%v err=%v", company.MinimumQuantity, err)
	}
	assertPromotionMinimum(t, conn, "catalog_product_promotions", "publication_id", fixture.repositoryCompanyPubID, "10")
}

func assertPromotionMinimumQuantityConstraints(t *testing.T, conn *pgx.Conn, fixture promotionThresholdMigrationFixture) {
	t.Helper()
	ctx := context.Background()
	for _, minimum := range []int{0, -1} {
		if _, err := conn.Exec(ctx, `INSERT INTO product_promotions
			(product_id,promotional_price_cents,minimum_quantity,active) VALUES($1,800,$2,TRUE)`, fixture.invalidLegacyProductID, minimum); err == nil {
			t.Fatalf("legacy minimum_quantity %d accepted", minimum)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO catalog_product_promotions
			(publication_id,promotional_price_cents,minimum_quantity,active) VALUES($1,800,$2,TRUE)`, fixture.invalidLegacyIndividualPubID, minimum); err == nil {
			t.Fatalf("runtime minimum_quantity %d accepted", minimum)
		}
	}
	if _, err := conn.Exec(ctx, `INSERT INTO catalog_product_promotions
		(publication_id,promotional_price_cents,minimum_quantity,active) VALUES($1,2000,3,TRUE)`, fixture.invalidLegacyIndividualPubID); err == nil {
		t.Fatal("promotion equal to normal price accepted")
	}
	if _, err := conn.Exec(ctx, `INSERT INTO catalog_product_promotions
		(publication_id,promotional_price_cents,minimum_quantity,starts_at,ends_at,active)
		VALUES($1,800,3,NOW(),NOW(),TRUE)`, fixture.invalidLegacyIndividualPubID); err == nil {
		t.Fatal("invalid promotion period accepted")
	}
	if _, err := conn.Exec(ctx, `INSERT INTO catalog_product_promotions
		(publication_id,promotional_price_cents,minimum_quantity,active) VALUES($1,800,3,TRUE)`, fixture.invalidLegacyIndividualPubID); err != nil {
		t.Fatalf("valid runtime threshold rejected: %v", err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO catalog_product_promotions
		(publication_id,promotional_price_cents,minimum_quantity,active) VALUES($1,700,NULL,TRUE)`, fixture.invalidLegacyIndividualPubID); err == nil {
		t.Fatal("second promotion for one publication accepted")
	}
	if _, err := conn.Exec(ctx, `DELETE FROM products WHERE id=$1`, fixture.invalidLegacyProductID); err != nil {
		t.Fatalf("delete Product cascade: %v", err)
	}
	var remaining int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM catalog_product_promotions WHERE publication_id=$1`, fixture.invalidLegacyIndividualPubID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("promotion cascade remaining=%d err=%v", remaining, err)
	}
}

func assertPromotionMinimum(t *testing.T, conn *pgx.Conn, table, key string, id int64, want string) {
	t.Helper()
	query := fmt.Sprintf(`SELECT minimum_quantity::text FROM %s WHERE %s=$1`, pgx.Identifier{table}.Sanitize(), pgx.Identifier{key}.Sanitize())
	var got *string
	if err := conn.QueryRow(context.Background(), query, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want == "" {
		if got != nil {
			t.Fatalf("%s %s=%d minimum_quantity=%v want NULL", table, key, id, got)
		}
		return
	}
	if got == nil || strings.TrimSpace(*got) != want {
		t.Fatalf("%s %s=%d minimum_quantity=%v want %s", table, key, id, got, want)
	}
}
