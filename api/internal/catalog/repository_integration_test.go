package catalog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type catalogFixture struct {
	pool                                   *pgxpool.Pool
	marker                                 string
	activeCategory, emptyCategory          int64
	companyCategory, companySubcategory    int64
	inactiveCategory                       int64
	activeSubcategory, secondSubcategory   int64
	inactiveSubcategory, hiddenSubcategory int64
	visible                                []int64
	individualVisibleBefore                int64
	companyOnly                            int64
	inactiveProduct, hiddenCategoryProduct int64
	hiddenSubcategoryProduct               int64
}

func TestRepositoryPostgreSQL(t *testing.T) {
	fixture := newCatalogFixture(t)
	repository := NewRepository(fixture.pool)
	ctx := context.Background()

	t.Run("category hierarchy and visibility", func(t *testing.T) {
		categories, err := repository.ListCategories(ctx, catalogaudience.Individual, LanguageFR)
		if err != nil {
			t.Fatal(err)
		}
		active := categoryByID(categories, fixture.activeCategory)
		if active == nil || active.IconKey != "grocery" || len(active.Subcategories) != 2 {
			t.Fatalf("active category hierarchy=%+v", active)
		}
		if active.Subcategories[0].ID != fixture.activeSubcategory || active.Subcategories[1].ID != fixture.secondSubcategory {
			t.Fatalf("persistent Subcategory order=%+v", active.Subcategories)
		}
		empty := categoryByID(categories, fixture.emptyCategory)
		if empty == nil || empty.Subcategories == nil || len(empty.Subcategories) != 0 {
			t.Fatalf("empty active category=%+v", empty)
		}
		if categoryByID(categories, fixture.inactiveCategory) != nil {
			t.Fatal("inactive category leaked")
		}
		if categoryPosition(categories, fixture.activeCategory) >= categoryPosition(categories, fixture.emptyCategory) {
			t.Fatalf("persistent Category order=%+v", categories)
		}
		for _, subcategory := range active.Subcategories {
			if subcategory.ID == fixture.inactiveSubcategory {
				t.Fatal("inactive subcategory leaked")
			}
		}
	})

	t.Run("localized taxonomy fallback identifiers order and icons", func(t *testing.T) {
		wantNames := map[Language]struct {
			category, firstSubcategory, secondSubcategory string
		}{
			LanguageFR: {fixture.marker + " zeta", fixture.marker + " zeta sub", fixture.marker + " alpha sub"},
			LanguageDE: {"DE " + fixture.marker, "DE sub " + fixture.marker, fixture.marker + " alpha sub"},
			LanguageIT: {"IT " + fixture.marker, "IT sub " + fixture.marker, "IT second " + fixture.marker},
			LanguageEN: {"EN " + fixture.marker, "EN sub " + fixture.marker, "EN second " + fixture.marker},
		}
		var baselineIDs []int64
		for _, language := range []Language{LanguageFR, LanguageDE, LanguageIT, LanguageEN} {
			categories, err := repository.ListCategories(ctx, catalogaudience.Individual, language)
			if err != nil {
				t.Fatal(err)
			}
			active := categoryByID(categories, fixture.activeCategory)
			empty := categoryByID(categories, fixture.emptyCategory)
			want := wantNames[language]
			if active == nil || active.Name != want.category || active.IconKey != "grocery" || len(active.Subcategories) != 2 ||
				active.Subcategories[0].ID != fixture.activeSubcategory || active.Subcategories[0].Name != want.firstSubcategory ||
				active.Subcategories[1].ID != fixture.secondSubcategory || active.Subcategories[1].Name != want.secondSubcategory {
				t.Fatalf("language %s active=%+v", language, active)
			}
			// La catégorie vide n'a volontairement aucune traduction : elle vérifie
			// simultanément le fallback FR et la conservation du LEFT JOIN.
			if empty == nil || empty.Name != fixture.marker+" alpha empty" || empty.IconKey != "generic-category" || len(empty.Subcategories) != 0 {
				t.Fatalf("language %s empty fallback=%+v", language, empty)
			}
			ids := make([]int64, len(categories))
			for i := range categories {
				ids[i] = categories[i].ID
			}
			if language == LanguageFR {
				baselineIDs = ids
			} else if fmt.Sprint(ids) != fmt.Sprint(baselineIDs) {
				t.Fatalf("language %s changed Category IDs/order: %v want %v", language, ids, baselineIDs)
			}
		}
	})

	t.Run("concurrent localized category reads remain request scoped", func(t *testing.T) {
		want := map[Language]string{
			LanguageFR: fixture.marker + " zeta",
			LanguageDE: "DE " + fixture.marker,
			LanguageIT: "IT " + fixture.marker,
			LanguageEN: "EN " + fixture.marker,
		}
		var wait sync.WaitGroup
		errorsFound := make(chan error, len(want)*4)
		for range 4 {
			for language, expected := range want {
				wait.Add(1)
				go func() {
					defer wait.Done()
					categories, err := repository.ListCategories(ctx, catalogaudience.Individual, language)
					if err == nil {
						category := categoryByID(categories, fixture.activeCategory)
						if category == nil || category.Name != expected {
							err = fmt.Errorf("language %s category=%+v want=%q", language, category, expected)
						}
					}
					errorsFound <- err
				}()
			}
		}
		wait.Wait()
		close(errorsFound)
		for err := range errorsFound {
			if err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("visible products exact data promotion and stock", func(t *testing.T) {
		page, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker, Page: 1, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != int64(len(fixture.visible)) || len(page.Items) != len(fixture.visible) {
			t.Fatalf("page total/items=%d/%d, want %d", page.Total, len(page.Items), len(fixture.visible))
		}
		for _, hidden := range []int64{fixture.inactiveProduct, fixture.hiddenCategoryProduct, fixture.hiddenSubcategoryProduct} {
			if productByID(page.Items, hidden) != nil {
				t.Fatalf("invisible product %d leaked", hidden)
			}
		}

		product := productByID(page.Items, fixture.visible[0])
		if product == nil {
			t.Fatal("exact product missing")
		}
		if product.PriceCents != 2147483000 || product.TaxRate.PostgreSQLString() != "8.10" ||
			value(product.UnitQuantity) != "1.250" || value(product.UnitContentValue) != "0.375" ||
			value(product.UnitContentUnit) != "KG" || value(product.WeightKg) != "2.125" ||
			value(product.Detail) == "" || value(product.Origin) == "" {
			t.Fatalf("exact product data=%+v", product)
		}
		if !product.HasPositiveStock || product.Promotion == nil ||
			product.Promotion.PromotionalPriceCents != 2000000000 || !product.Promotion.Active {
			t.Fatalf("positive stock/promotion=%+v", product)
		}
		if !product.HasImage {
			t.Fatal("non-null image path reported as no image")
		}
		if productByID(page.Items, fixture.visible[1]).HasImage {
			t.Fatal("null image path reported as an image")
		}
		if product.Promotion.StartsAt == nil || product.Promotion.EndsAt == nil {
			t.Fatal("promotion timestamps not preserved")
		}
		if productByID(page.Items, fixture.visible[1]).HasPositiveStock {
			t.Fatal("zero stock reported positive")
		}
		if productByID(page.Items, fixture.visible[2]).HasPositiveStock {
			t.Fatal("missing stock reported positive")
		}
		if promotion := productByID(page.Items, fixture.visible[1]).Promotion; promotion == nil || promotion.Active {
			t.Fatalf("inactive promotion not preserved: %+v", promotion)
		}
		if promotion := productByID(page.Items, fixture.visible[2]).Promotion; promotion == nil || promotion.StartsAt == nil {
			t.Fatalf("future promotion not preserved: %+v", promotion)
		}
		if promotion := productByID(page.Items, fixture.visible[3]).Promotion; promotion == nil || promotion.EndsAt == nil {
			t.Fatalf("expired promotion not preserved: %+v", promotion)
		}
		if productByID(page.Items, fixture.visible[4]).Promotion != nil {
			t.Fatal("absent promotion became non-nil")
		}
	})

	t.Run("filters are independent and intersect", func(t *testing.T) {
		categoryPage, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{CategoryID: &fixture.activeCategory, Query: fixture.marker, Page: 1, Limit: 100})
		if err != nil || categoryPage.Total != int64(len(fixture.visible)) {
			t.Fatalf("category filter=%+v, %v", categoryPage, err)
		}
		subPage, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{SubcategoryID: &fixture.secondSubcategory, Query: fixture.marker, Page: 1, Limit: 100})
		if err != nil || subPage.Total != 1 || subPage.Items[0].ID != fixture.visible[6] {
			t.Fatalf("subcategory filter=%+v, %v", subPage, err)
		}
		mismatch, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{CategoryID: &fixture.emptyCategory, SubcategoryID: &fixture.activeSubcategory, Query: fixture.marker, Page: 1, Limit: 100})
		if err != nil || mismatch.Total != 0 || mismatch.Items == nil || len(mismatch.Items) != 0 {
			t.Fatalf("mismatched filters=%+v, %v", mismatch, err)
		}
	})

	t.Run("all specialized filter forms preserve totals and identifiers", func(t *testing.T) {
		unfiltered, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Page: 1, Limit: 100})
		if err != nil || unfiltered.Total != fixture.individualVisibleBefore+int64(len(fixture.visible)) {
			t.Fatalf("unfiltered total=%d want=%d err=%v", unfiltered.Total, fixture.individualVisibleBefore+int64(len(fixture.visible)), err)
		}
		tests := []struct {
			name   string
			filter ProductFilter
			want   []int64
		}{
			{"category", ProductFilter{CategoryID: &fixture.activeCategory}, fixture.visible},
			{"subcategory", ProductFilter{SubcategoryID: &fixture.activeSubcategory}, fixture.visible[:6]},
			{"search", ProductFilter{Query: fixture.marker}, fixture.visible},
			{"category subcategory", ProductFilter{CategoryID: &fixture.activeCategory, SubcategoryID: &fixture.activeSubcategory}, fixture.visible[:6]},
			{"category search", ProductFilter{CategoryID: &fixture.activeCategory, Query: fixture.marker}, fixture.visible},
			{"subcategory search", ProductFilter{SubcategoryID: &fixture.activeSubcategory, Query: fixture.marker}, fixture.visible[:6]},
			{"all", ProductFilter{CategoryID: &fixture.activeCategory, SubcategoryID: &fixture.activeSubcategory, Query: fixture.marker}, fixture.visible[:6]},
		}
		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				test.filter.Page, test.filter.Limit = 1, 100
				page, err := repository.ListProducts(ctx, catalogaudience.Individual, test.filter)
				if err != nil || page.Total != int64(len(test.want)) || len(page.Items) != len(test.want) {
					t.Fatalf("page total/items=%d/%d want=%d err=%v", page.Total, len(page.Items), len(test.want), err)
				}
				for _, id := range test.want {
					if productByID(page.Items, id) == nil {
						t.Fatalf("product %d missing from %+v", id, page.Items)
					}
				}
			})
		}
	})

	t.Run("literal search and nullable columns", func(t *testing.T) {
		queries := map[string]int64{
			strings.ToLower(fixture.marker + "-REF-SPECIAL"): fixture.visible[0],
			"needle-name":   fixture.visible[1],
			"needle-detail": fixture.visible[2],
			"needle-origin": fixture.visible[3],
			`%_\`:           fixture.visible[0],
		}
		for query, wantID := range queries {
			page, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: query, Page: 1, Limit: 100})
			if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != wantID {
				t.Fatalf("query %q page=%+v err=%v", query, page, err)
			}
		}
		page, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker + " NULLABLE", Page: 1, Limit: 100})
		if err != nil || page.Total != 1 || page.Items[0].Detail != nil || page.Items[0].Origin != nil {
			t.Fatalf("nullable search row=%+v, %v", page, err)
		}
	})

	t.Run("ordering pagination total and page beyond end", func(t *testing.T) {
		first, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker, Page: 1, Limit: 2})
		if err != nil || first.Total != int64(len(fixture.visible)) || len(first.Items) != 2 {
			t.Fatalf("first page=%+v, %v", first, err)
		}
		if strings.ToLower(first.Items[0].Name) > strings.ToLower(first.Items[1].Name) {
			t.Fatalf("name order=%q then %q", first.Items[0].Name, first.Items[1].Name)
		}
		if strings.EqualFold(first.Items[0].Name, first.Items[1].Name) && first.Items[0].ID > first.Items[1].ID {
			t.Fatalf("id tie-break=%d then %d", first.Items[0].ID, first.Items[1].ID)
		}
		beyond, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker, Page: 10, Limit: 2})
		if err != nil || beyond.Total != int64(len(fixture.visible)) || beyond.Items == nil || len(beyond.Items) != 0 {
			t.Fatalf("beyond page=%+v, %v", beyond, err)
		}
	})

	t.Run("visible image lookup", func(t *testing.T) {
		path, err := repository.FindVisibleProductImagePath(ctx, catalogaudience.Individual, fixture.visible[0])
		if err != nil || value(path) != "catalog/test/image.png" {
			t.Fatalf("image path=%v, %v", path, err)
		}
		path, err = repository.FindVisibleProductImagePath(ctx, catalogaudience.Individual, fixture.visible[1])
		if err != nil || path != nil {
			t.Fatalf("fallback path=%v, %v", path, err)
		}
		_, err = repository.FindVisibleProductImagePath(ctx, catalogaudience.Individual, fixture.inactiveProduct)
		if !errors.Is(err, ErrVisibleProductNotFound) {
			t.Fatalf("invisible image error=%v", err)
		}
	})

	t.Run("audiences isolate taxonomy products prices promotions and images", func(t *testing.T) {
		companyCategories, err := repository.ListCategories(ctx, catalogaudience.Company, LanguageFR)
		if err != nil || categoryByID(companyCategories, fixture.companyCategory) == nil || categoryByID(companyCategories, fixture.activeCategory) != nil {
			t.Fatalf("company taxonomy=%+v err=%v", companyCategories, err)
		}
		individual, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker, Page: 1, Limit: 100})
		if err != nil || productByID(individual.Items, fixture.companyOnly) != nil {
			t.Fatalf("individual isolation=%+v err=%v", individual, err)
		}
		company, err := repository.ListProducts(ctx, catalogaudience.Company, ProductFilter{Query: fixture.marker, Page: 1, Limit: 100})
		shared := productByID(company.Items, fixture.visible[0])
		companyOnly := productByID(company.Items, fixture.companyOnly)
		if err != nil || company.Total != 2 || shared == nil || companyOnly == nil || shared.PriceCents != 800 || shared.Promotion != nil ||
			shared.CategoryID != fixture.companyCategory || shared.SubcategoryID != fixture.companySubcategory {
			t.Fatalf("company publications=%+v err=%v", company, err)
		}
		if _, err := repository.FindVisibleProductImagePath(ctx, catalogaudience.Individual, fixture.companyOnly); !errors.Is(err, ErrVisibleProductNotFound) {
			t.Fatalf("company-only image visible to Individual: %v", err)
		}
		if _, err := repository.FindVisibleProductImagePath(ctx, catalogaudience.Company, fixture.visible[1]); !errors.Is(err, ErrVisibleProductNotFound) {
			t.Fatalf("individual-only image visible to Company: %v", err)
		}
		var stockBefore, stockAfter string
		if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.visible[0]).Scan(&stockBefore); err != nil {
			t.Fatal(err)
		}
		catalogExec(t, fixture.pool, `UPDATE catalog_product_publications SET active=FALSE WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, fixture.visible[0])
		if hidden, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker, Page: 1, Limit: 100}); err != nil || productByID(hidden.Items, fixture.visible[0]) != nil {
			t.Fatalf("deactivated Individual publication leaked: %+v %v", hidden, err)
		}
		if stillVisible, err := repository.ListProducts(ctx, catalogaudience.Company, ProductFilter{Query: fixture.marker, Page: 1, Limit: 100}); err != nil || productByID(stillVisible.Items, fixture.visible[0]) == nil {
			t.Fatalf("Company publication changed with Individual: %+v %v", stillVisible, err)
		}
		catalogExec(t, fixture.pool, `UPDATE catalog_product_publications SET active=TRUE WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, fixture.visible[0])
		if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.visible[0]).Scan(&stockAfter); err != nil || stockAfter != stockBefore {
			t.Fatalf("global stock changed: %s/%s err=%v", stockBefore, stockAfter, err)
		}
	})

	t.Run("cart batch uses exact requested stock and audience visibility", func(t *testing.T) {
		one, _ := orders.ParseQuantity("1")
		exactStock, _ := orders.ParseQuantity("9.875")
		products, err := repository.FindCartProducts(ctx, catalogaudience.Individual, []CartValidationItem{
			{ProductID: fixture.visible[1], Quantity: one},
			{ProductID: fixture.hiddenCategoryProduct, Quantity: one},
			{ProductID: fixture.companyOnly, Quantity: one},
			{ProductID: fixture.visible[0], Quantity: exactStock},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(products) != 2 || products[0].ID != fixture.visible[1] || products[0].HasPositiveStock ||
			products[1].ID != fixture.visible[0] || !products[1].HasPositiveStock {
			t.Fatalf("cart products=%+v", products)
		}
		tooMuch, _ := orders.ParseQuantity("9.876")
		products, err = repository.FindCartProducts(ctx, catalogaudience.Individual,
			[]CartValidationItem{{ProductID: fixture.visible[0], Quantity: tooMuch}})
		if err != nil || len(products) != 1 || products[0].HasPositiveStock {
			t.Fatalf("insufficient stock=%+v error=%v", products, err)
		}
	})

	t.Run("canceled context reaches pgx", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		_, err := repository.ListProducts(canceled, catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40})
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled error=%v", err)
		}
	})

	t.Run("concurrent reads share no mutable repository state", func(t *testing.T) {
		const workers = 8
		var wait sync.WaitGroup
		errorsFound := make(chan error, workers)
		for range workers {
			wait.Add(1)
			go func() {
				defer wait.Done()
				page, err := repository.ListProducts(ctx, catalogaudience.Individual, ProductFilter{Query: fixture.marker, Page: 1, Limit: 100})
				if err == nil && (page.Total != int64(len(fixture.visible)) || len(page.Items) != len(fixture.visible)) {
					err = fmt.Errorf("unexpected concurrent page: %d/%d", page.Total, len(page.Items))
				}
				errorsFound <- err
			}()
		}
		wait.Wait()
		close(errorsFound)
		for err := range errorsFound {
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}

func newCatalogFixture(t *testing.T) catalogFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "catalog", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	stamp := time.Now().UnixNano()
	marker := fmt.Sprintf("G7C%d", stamp)
	f := catalogFixture{pool: pool, marker: marker}
	// Installer le nettoyage avant le premier INSERT garantit l'isolation même si
	// une assertion de préparation interrompt la fixture à mi-chemin.
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM products WHERE reference LIKE $1`, marker+"%")
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM subcategories WHERE name LIKE $1`, marker+"%")
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM categories WHERE name LIKE $1`, marker+"%")
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_categories WHERE name LIKE $1`, marker+"%")
		pool.Close()
	})

	insertCategory := func(name string, active bool) int64 {
		var id int64
		catalogScan(t, pool, `INSERT INTO categories(name,active) VALUES($1,$2) RETURNING id`, &id, name, active)
		return id
	}
	f.activeCategory = insertCategory(marker+" zeta", true)
	f.emptyCategory = insertCategory(marker+" alpha empty", true)
	f.inactiveCategory = insertCategory(marker+" hidden", false)
	insertSubcategory := func(categoryID int64, name string, active bool) int64 {
		var id int64
		catalogScan(t, pool, `INSERT INTO subcategories(category_id,name,active) VALUES($1,$2,$3) RETURNING id`, &id, categoryID, name, active)
		return id
	}
	f.activeSubcategory = insertSubcategory(f.activeCategory, marker+" zeta sub", true)
	f.secondSubcategory = insertSubcategory(f.activeCategory, marker+" alpha sub", true)
	f.inactiveSubcategory = insertSubcategory(f.activeCategory, marker+" hidden sub", false)
	f.hiddenSubcategory = insertSubcategory(f.inactiveCategory, marker+" active child", true)
	catalogScan(t, pool, `INSERT INTO categories(customer_type,name,active) VALUES('COMPANY',$1,TRUE) RETURNING id`, &f.companyCategory, marker+" company")
	catalogScan(t, pool, `INSERT INTO subcategories(customer_type,category_id,name,active) VALUES('COMPANY',$1,$2,TRUE) RETURNING id`, &f.companySubcategory, f.companyCategory, marker+" company sub")
	catalogExec(t, pool, `UPDATE categories SET icon_key='grocery' WHERE id=$1`, f.activeCategory)
	catalogExec(t, pool, `INSERT INTO category_translations(category_id,language,name) VALUES
		($1,'de',$2),($1,'it',$3),($1,'en',$4)`, f.activeCategory,
		"DE "+marker, "IT "+marker, "EN "+marker)
	catalogExec(t, pool, `INSERT INTO subcategory_translations(subcategory_id,language,name) VALUES
		($1,'de',$3),($1,'it',$4),($1,'en',$5),
		($2,'it',$6),($2,'en',$7)`, f.activeSubcategory, f.secondSubcategory,
		"DE sub "+marker, "IT sub "+marker, "EN sub "+marker,
		"IT second "+marker, "EN second "+marker)

	var taxID int64
	catalogScan(t, pool, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, &taxID, marker+" tax")
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)
        FROM products AS p
        JOIN catalog_product_publications AS publication ON publication.product_id = p.id
        JOIN categories AS c ON c.id = publication.category_id
        JOIN subcategories AS sc
          ON sc.id = publication.subcategory_id
         AND sc.category_id = publication.category_id
         AND sc.customer_type = publication.customer_type
        WHERE publication.customer_type = 'INDIVIDUAL'
          AND publication.active = TRUE
          AND c.active = TRUE
          AND sc.active = TRUE`).Scan(&f.individualVisibleBefore); err != nil {
		t.Fatal(err)
	}
	insertProduct := func(reference, name string, categoryID, subcategoryID int64, active bool, detail, origin *string, exact bool) int64 {
		var id int64
		price := int32(1200)
		var unitQuantity, contentValue, contentUnit, weight, imagePath *string
		if exact {
			price = 2147483000
			unitQuantity = ptr("1.250")
			contentValue = ptr("0.375")
			contentUnit = ptr("KG")
			weight = ptr("2.125")
			imagePath = ptr("catalog/test/image.png")
		}
		catalogScan(t, pool, `INSERT INTO products
            (reference,name,detail,category_id,subcategory_id,price_cents,unit,
             unit_quantity,unit_content_value,unit_content_unit,weight_kg,origin,
             image_path,tax_category_id,minimum_stock,active)
            VALUES($1,$2,$3,$4,$5,$6,'KG',$7,$8,$9,$10,$11,$12,$13,0,$14) RETURNING id`,
			&id, reference, name, detail, categoryID, subcategoryID, price,
			unitQuantity, contentValue, contentUnit, weight, origin, imagePath, taxID, active)
		return id
	}
	detailSpecial, originExact := "literal special "+marker+` %_\`, "Suisse "+marker
	first := insertProduct(marker+"-REF-SPECIAL", marker+" Alpha", f.activeCategory, f.activeSubcategory, true, &detailSpecial, &originExact, true)
	second := insertProduct(marker+"-REF-2", marker+" needle-name", f.activeCategory, f.activeSubcategory, true, nil, ptr("France"), false)
	third := insertProduct(marker+"-REF-3", marker+" Bravo", f.activeCategory, f.activeSubcategory, true, ptr("needle-detail"), nil, false)
	fourth := insertProduct(marker+"-REF-4", marker+" Charlie", f.activeCategory, f.activeSubcategory, true, nil, ptr("needle-origin"), false)
	fifth := insertProduct(marker+"-REF-5", marker+" Delta", f.activeCategory, f.activeSubcategory, true, nil, nil, false)
	sixth := insertProduct(marker+"-REF-6", marker+" NULLABLE", f.activeCategory, f.activeSubcategory, true, nil, nil, false)
	seventh := insertProduct(marker+"-REF-7", marker+" Zulu", f.activeCategory, f.secondSubcategory, true, nil, nil, false)
	f.visible = []int64{first, second, third, fourth, fifth, sixth, seventh}
	f.inactiveProduct = insertProduct(marker+"-HIDDEN-1", marker+" hidden product", f.activeCategory, f.activeSubcategory, false, nil, nil, false)
	f.hiddenCategoryProduct = insertProduct(marker+"-HIDDEN-2", marker+" hidden category product", f.inactiveCategory, f.hiddenSubcategory, true, nil, nil, false)
	f.hiddenSubcategoryProduct = insertProduct(marker+"-HIDDEN-3", marker+" hidden subcategory product", f.activeCategory, f.inactiveSubcategory, true, nil, nil, false)
	f.companyOnly = insertProduct(marker+"-COMPANY-ONLY", marker+" Company only", f.activeCategory, f.activeSubcategory, true, nil, nil, false)
	catalogExec(t, pool, `DELETE FROM catalog_product_publications WHERE product_id=$1 AND customer_type='INDIVIDUAL'`, f.companyOnly)
	catalogExec(t, pool, `INSERT INTO catalog_product_publications(product_id,customer_type,category_id,subcategory_id,price_cents,active)
        VALUES($1,'COMPANY',$2,$3,700,TRUE),($4,'COMPANY',$2,$3,800,TRUE)`, f.companyOnly, f.companyCategory, f.companySubcategory, first)

	catalogExec(t, pool, `INSERT INTO stocks(product_id,quantity) VALUES($1,9.875),($2,0),($3,1.000)`, first, second, fourth)
	now := time.Now().UTC().Truncate(time.Microsecond)
	catalogExec(t, pool, `INSERT INTO product_promotions(product_id,promotional_price_cents,starts_at,ends_at,active)
        VALUES($1,2000000000,$2,$3,TRUE),($4,1000,NULL,NULL,FALSE),
              ($5,1000,$6,NULL,TRUE),($7,1000,NULL,$8,TRUE)`,
		first, now.Add(-time.Hour), now.Add(time.Hour), second, third, now.Add(time.Hour), fourth, now.Add(-time.Hour))

	return f
}

func categoryByID(categories []Category, id int64) *Category {
	for i := range categories {
		if categories[i].ID == id {
			return &categories[i]
		}
	}
	return nil
}

func categoryPosition(categories []Category, id int64) int {
	for index := range categories {
		if categories[index].ID == id {
			return index
		}
	}
	return -1
}

func productByID(products []Product, id int64) *Product {
	for i := range products {
		if products[i].ID == id {
			return &products[i]
		}
	}
	return nil
}

func value[T any](pointer *T) T {
	if pointer == nil {
		var zero T
		return zero
	}
	return *pointer
}

func ptr[T any](value T) *T { return &value }

func catalogExec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func catalogScan(t *testing.T, pool *pgxpool.Pool, query string, destination any, args ...any) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), query, args...).Scan(destination); err != nil {
		t.Fatal(err)
	}
}
