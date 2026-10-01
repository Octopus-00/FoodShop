package migrations_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"foodshop/api/internal/migrations"
	"foodshop/api/internal/products"

	"github.com/jackc/pgx/v5"
)

func TestFoodShopCatalogTaxonomyMigrationPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78)).Run(); err != nil {
		t.Fatalf("migrate through 078: %v", err)
	}
	if _, err := conn.Exec(context.Background(), `SELECT
		setval(pg_get_serial_sequence('categories','id'),500,TRUE),
		setval(pg_get_serial_sequence('subcategories','id'),1000,TRUE)`); err != nil {
		t.Fatalf("move taxonomy sequences away from local fixture IDs: %v", err)
	}
	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 79))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 079: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	assertFoodShopCatalogTaxonomy(t, conn)
	assertFoodShopCatalogTaxonomyIDsAndDryRun(t, conn)

	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='079_load_foodshop_catalog_taxonomy'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 079 application count=%d err=%v", applied, err)
	}
}

func TestFoodShopCatalogTaxonomyMigrationRequires077And078PostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 76)).Run(); err != nil {
		t.Fatal(err)
	}
	err := migrations.NewRunner(conn, claimsMigrationDirectoryOnly(t, "079_load_foodshop_catalog_taxonomy.sql")).Run()
	if err == nil || !strings.Contains(err.Error(), "077 and 078 must be applied first") {
		t.Fatalf("missing migration dependency error=%v", err)
	}
	assertMigration079NotApplied(t, conn)
}

func TestFoodShopCatalogTaxonomyMigrationRequiresSchemaPostgreSQL(t *testing.T) {
	for _, test := range []struct {
		name, mutation, message string
	}{
		{"table", `DROP TABLE subcategory_translations`, "required catalog tables are missing"},
		{"column", `ALTER TABLE categories DROP COLUMN icon_key`, "required taxonomy columns are missing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			conn, _ := claimsMigrationDatabase(t)
			if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78)).Run(); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Exec(context.Background(), test.mutation); err != nil {
				t.Fatal(err)
			}
			err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 79)).Run()
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("missing schema preflight error=%v", err)
			}
			assertMigration079NotApplied(t, conn)
		})
	}
}

func TestFoodShopCatalogTaxonomyMigrationRejectsNonEmptyCatalogPostgreSQL(t *testing.T) {
	for _, test := range []struct {
		name string
		seed func(*testing.T, *pgx.Conn)
	}{
		{"category", func(t *testing.T, conn *pgx.Conn) { seedMigration079Category(t, conn) }},
		{"subcategory", func(t *testing.T, conn *pgx.Conn) { _, _ = seedMigration079Subcategory(t, conn) }},
		{"category_translation", seedMigration079CategoryTranslation},
		{"subcategory_translation", seedMigration079SubcategoryTranslation},
		{"product", func(t *testing.T, conn *pgx.Conn) { seedMigration079Product(t, conn) }},
		{"publication", seedMigration079Publication},
	} {
		t.Run(test.name, func(t *testing.T) {
			conn, _ := claimsMigrationDatabase(t)
			if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78)).Run(); err != nil {
				t.Fatal(err)
			}
			test.seed(t, conn)
			before := migration079CatalogSnapshot(t, conn)
			err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 79)).Run()
			if err == nil || !strings.Contains(err.Error(), "catalog must be empty") {
				t.Fatalf("non-empty %s preflight error=%v", test.name, err)
			}
			if after := migration079CatalogSnapshot(t, conn); after != before {
				t.Fatalf("non-empty %s state changed\nbefore=%s\nafter=%s", test.name, before, after)
			}
			assertMigration079NotApplied(t, conn)
		})
	}
}

func TestFoodShopCatalogTaxonomyMigrationRollsBackAtomicallyPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78)).Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `ALTER TABLE category_translations
		ADD CONSTRAINT test_reject_migration_079_de CHECK (language <> 'de')`); err != nil {
		t.Fatal(err)
	}

	err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 79)).Run()
	if err == nil {
		t.Fatal("migration 079 unexpectedly succeeded despite injected translation failure")
	}
	for _, table := range []string{"categories", "subcategories", "category_translations", "subcategory_translations"} {
		if got := countRows(t, conn, table); got != 0 {
			t.Fatalf("%s contains %d rows after rollback", table, got)
		}
	}
	assertMigration079NotApplied(t, conn)
}

func assertFoodShopCatalogTaxonomy(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	for table, want := range map[string]int{
		"categories": 7, "subcategories": 36,
		"category_translations": 21, "subcategory_translations": 108,
		"products": 0, "catalog_product_publications": 0,
	} {
		if got := countRows(t, conn, table); got != want {
			t.Fatalf("%s count=%d want=%d", table, got, want)
		}
	}

	var company, inactive, frenchTranslations, orphaned int
	if err := conn.QueryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM categories WHERE customer_type='COMPANY') +
		(SELECT COUNT(*) FROM subcategories WHERE customer_type='COMPANY'),
		(SELECT COUNT(*) FROM categories WHERE NOT active) +
		(SELECT COUNT(*) FROM subcategories WHERE NOT active),
		(SELECT COUNT(*) FROM category_translations WHERE language='fr') +
		(SELECT COUNT(*) FROM subcategory_translations WHERE language='fr'),
		(SELECT COUNT(*) FROM subcategories s LEFT JOIN categories c
		 ON c.customer_type=s.customer_type AND c.id=s.category_id WHERE c.id IS NULL)`).Scan(
		&company, &inactive, &frenchTranslations, &orphaned); err != nil {
		t.Fatal(err)
	}
	if company != 0 || inactive != 0 || frenchTranslations != 0 || orphaned != 0 {
		t.Fatalf("company=%d inactive=%d fr_translations=%d orphans=%d", company, inactive, frenchTranslations, orphaned)
	}

	rows, err := conn.Query(ctx, `SELECT c.display_order,c.name,c.icon_key,
		MAX(ct.name) FILTER (WHERE ct.language='de'),
		MAX(ct.name) FILTER (WHERE ct.language='it'),
		MAX(ct.name) FILTER (WHERE ct.language='en')
		FROM categories c JOIN category_translations ct ON ct.category_id=c.id
		GROUP BY c.id ORDER BY c.display_order`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := []string{
		"1|ÉPICERIE|grocery|Lebensmittel|Alimentari|Groceries",
		"2|PRODUITS FRAIS|dairy|Frischeprodukte|Prodotti freschi|Fresh products",
		"3|BOULANGERIE & PÂTISSERIE|generic-category|Brot & Backwaren|Pane & pasticceria|Bakery & pastries",
		"4|BISCUITS & SUCRERIES|generic-category|Kekse & Süsswaren|Biscotti & dolci|Biscuits & sweets",
		"5|SNACKS & APÉRITIFS|generic-category|Snacks & Apéro|Snack & aperitivi|Snacks & savoury bites",
		"6|BOISSONS SANS ALCOOL|drinks|Alkoholfreie Getränke|Bevande analcoliche|Non-alcoholic drinks",
		"7|HYGIÈNE & MAISON|cleaning|Körperpflege & Haushalt|Igiene & casa|Personal care & household",
	}
	var got []string
	for rows.Next() {
		var order int
		var fr, icon, de, it, en string
		if err := rows.Scan(&order, &fr, &icon, &de, &it, &en); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d|%s|%s|%s|%s|%s", order, fr, icon, de, it, en))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Category authority mismatch\ngot=%q\nwant=%q", got, want)
	}

	// This digest covers every parent/name/order and all three translations for
	// the 36 Subcategories. The readable authority remains in migration 079.
	var serialized string
	if err := conn.QueryRow(ctx, `SELECT string_agg(
		parent.name || '|' || s.display_order || '|' || s.name || '|' ||
		de.name || '|' || it.name || '|' || en.name, E'\n'
		ORDER BY parent.display_order,s.display_order)
		FROM subcategories s
		JOIN categories parent ON parent.id=s.category_id
		JOIN subcategory_translations de ON de.subcategory_id=s.id AND de.language='de'
		JOIN subcategory_translations it ON it.subcategory_id=s.id AND it.language='it'
		JOIN subcategory_translations en ON en.subcategory_id=s.id AND en.language='en'`).Scan(&serialized); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(serialized))
	const wantSubcategoryDigest = "a0028298cdfa01b6ee1b28880833693f75535af43f18ceee3e0633a458c4e087"
	if hex.EncodeToString(digest[:]) != wantSubcategoryDigest {
		t.Fatalf("Subcategory authority digest=%s\n%s", hex.EncodeToString(digest[:]), serialized)
	}
}

func assertFoodShopCatalogTaxonomyIDsAndDryRun(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	rows, err := conn.Query(ctx, `SELECT c.id,s.id,c.name,s.name
		FROM subcategories s JOIN categories c ON c.id=s.category_id
		ORDER BY c.display_order,s.display_order`)
	if err != nil {
		t.Fatal(err)
	}
	type pair struct {
		categoryID, subcategoryID int64
		category, subcategory     string
	}
	var pairs []pair
	mapping := make(map[string]struct {
		id            int64
		subcategories map[string]int64
	})
	for rows.Next() {
		var item pair
		if err := rows.Scan(&item.categoryID, &item.subcategoryID, &item.category, &item.subcategory); err != nil {
			t.Fatal(err)
		}
		category, exists := mapping[item.category]
		if !exists {
			category = struct {
				id            int64
				subcategories map[string]int64
			}{id: item.categoryID, subcategories: make(map[string]int64)}
		} else if category.id != item.categoryID {
			t.Fatalf("ambiguous Category name %q", item.category)
		}
		if _, duplicate := category.subcategories[item.subcategory]; duplicate {
			t.Fatalf("ambiguous Subcategory name %q under %q", item.subcategory, item.category)
		}
		category.subcategories[item.subcategory] = item.subcategoryID
		mapping[item.category] = category
		pairs = append(pairs, item)
	}
	rows.Close()
	if len(pairs) != 36 {
		t.Fatalf("resolved taxonomy pairs=%d", len(pairs))
	}
	if pairs[0].categoryID <= 500 || pairs[0].subcategoryID <= 1000 {
		t.Fatalf("taxonomy IDs were not generated from the moved sequences: %+v", pairs[0])
	}
	grocery, exists := mapping["ÉPICERIE"]
	if len(mapping) != 7 || !exists || grocery.id == 0 || len(grocery.subcategories) != 17 ||
		grocery.subcategories["Riz"] == 0 || grocery.subcategories["Boulgour & Couscous"] == 0 {
		t.Fatalf("natural-name ID mapping is incomplete: categories=%d grocery=%+v", len(mapping), grocery)
	}

	var taxCategoryID int64
	if err := conn.QueryRow(ctx, `SELECT id FROM tax_categories WHERE active ORDER BY id LIMIT 1`).Scan(&taxCategoryID); err != nil {
		t.Fatal(err)
	}
	type publication struct {
		CustomerType  string `json:"customer_type"`
		CategoryID    string `json:"category_id"`
		SubcategoryID string `json:"subcategory_id"`
		PriceCents    int32  `json:"price_cents"`
		Active        bool   `json:"active"`
	}
	type importedProduct struct {
		Operation        string        `json:"operation"`
		ImportID         string        `json:"import_id"`
		Name             string        `json:"name"`
		Detail           *string       `json:"detail"`
		Unit             string        `json:"unit"`
		UnitQuantity     *string       `json:"unit_quantity"`
		UnitContentValue *string       `json:"unit_content_value"`
		UnitContentUnit  *string       `json:"unit_content_unit"`
		WeightKg         *string       `json:"weight_kg"`
		Origin           *string       `json:"origin"`
		TaxCategoryID    string        `json:"tax_category_id"`
		MinimumStock     string        `json:"minimum_stock"`
		Publications     []publication `json:"publications"`
	}
	document := struct {
		SchemaVersion int               `json:"schema_version"`
		ProductCount  int               `json:"product_count"`
		Products      []importedProduct `json:"products"`
	}{SchemaVersion: 2, ProductCount: len(pairs), Products: make([]importedProduct, 0, len(pairs))}
	for index, item := range pairs {
		document.Products = append(document.Products, importedProduct{
			Operation: "create", ImportID: fmt.Sprintf("taxonomy-pair-%02d", index+1),
			Name: fmt.Sprintf("Validation %s", item.subcategory), Unit: "PIECE",
			TaxCategoryID: strconv.FormatInt(taxCategoryID, 10), MinimumStock: "0",
			Publications: []publication{{CustomerType: "INDIVIDUAL",
				CategoryID: strconv.FormatInt(item.categoryID, 10), SubcategoryID: strconv.FormatInt(item.subcategoryID, 10),
				PriceCents: 100, Active: true}},
		})
	}
	payload, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	repository := products.NewRepository(conn)
	service := products.NewProductService(repository, nil, nil)
	request := httptest.NewRequest(http.MethodPost, "/admin/products/import/validate", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	products.NewHandler(service).ValidateImport(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("Product Import V2 dry-run status=%d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Valid   bool `json:"valid"`
		Summary struct {
			Total, Created int
		} `json:"summary"`
		Errors []products.ProductImportError `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Valid || result.Summary.Total != 36 || result.Summary.Created != 36 || len(result.Errors) != 0 {
		t.Fatalf("Product Import V2 dry-run result=%+v body=%s", result, response.Body.String())
	}
	if countRows(t, conn, "products") != 0 || countRows(t, conn, "catalog_product_publications") != 0 {
		t.Fatal("Product Import V2 dry-run mutated the catalog")
	}
}

func claimsMigrationDirectoryOnly(t *testing.T, names ...string) string {
	t.Helper()
	directory := t.TempDir()
	for _, name := range names {
		contents, err := os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, name), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func seedMigration079Category(t *testing.T, conn *pgx.Conn) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO categories(name,customer_type,active)
		VALUES('Préexistante','INDIVIDUAL',TRUE) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func seedMigration079Subcategory(t *testing.T, conn *pgx.Conn) (int64, int64) {
	t.Helper()
	categoryID := seedMigration079Category(t, conn)
	var subcategoryID int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO subcategories(category_id,name,customer_type,active)
		VALUES($1,'Préexistante','INDIVIDUAL',TRUE) RETURNING id`, categoryID).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	return categoryID, subcategoryID
}

func seedMigration079CategoryTranslation(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	categoryID := seedMigration079Category(t, conn)
	if _, err := conn.Exec(context.Background(), `INSERT INTO category_translations(category_id,language,name)
		VALUES($1,'de','Vorhanden')`, categoryID); err != nil {
		t.Fatal(err)
	}
}

func seedMigration079SubcategoryTranslation(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	_, subcategoryID := seedMigration079Subcategory(t, conn)
	if _, err := conn.Exec(context.Background(), `INSERT INTO subcategory_translations(subcategory_id,language,name)
		VALUES($1,'de','Vorhanden')`, subcategoryID); err != nil {
		t.Fatal(err)
	}
}

func seedMigration079Product(t *testing.T, conn *pgx.Conn) int64 {
	t.Helper()
	categoryID, subcategoryID := seedMigration079Subcategory(t, conn)
	var taxID, productID int64
	if err := conn.QueryRow(context.Background(), `SELECT id FROM tax_categories ORDER BY id LIMIT 1`).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(context.Background(), `INSERT INTO products
		(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
		VALUES('MIGRATION-079','Préexistant',$1,$2,100,'PIECE',$3,0,TRUE) RETURNING id`,
		categoryID, subcategoryID, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	return productID
}

func seedMigration079Publication(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	seedMigration079Product(t, conn)
	if countRows(t, conn, "catalog_product_publications") == 0 {
		t.Fatal("legacy Product bridge did not create the pre-existing Publication fixture")
	}
}

func migration079CatalogSnapshot(t *testing.T, conn *pgx.Conn) string {
	t.Helper()
	parts := make([]string, 0, 6)
	for _, table := range []string{"categories", "subcategories", "category_translations", "subcategory_translations", "products", "catalog_product_publications"} {
		var snapshot string
		query := fmt.Sprintf(`SELECT COALESCE(jsonb_agg(to_jsonb(item) ORDER BY to_jsonb(item)::text)::text,'[]')
			FROM %s AS item`, table)
		if err := conn.QueryRow(context.Background(), query).Scan(&snapshot); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, table+":"+snapshot)
	}
	return strings.Join(parts, "\n")
}

func assertMigration079NotApplied(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	var applied bool
	if err := conn.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM schema_migrations
		WHERE version='079_load_foodshop_catalog_taxonomy')`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("migration 079 was recorded despite failure")
	}
}
