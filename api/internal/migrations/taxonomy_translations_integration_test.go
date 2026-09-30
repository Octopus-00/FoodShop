package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"foodshop/api/internal/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type taxonomyRowSnapshot struct {
	ID           int64
	ParentID     *int64
	Name         string
	CustomerType string
	DisplayOrder int
	Active       bool
}

type taxonomyMigrationFixture struct {
	categories       []taxonomyRowSnapshot
	subcategories    []taxonomyRowSnapshot
	products         string
	publications     string
	productCount     int
	publicationCount int
}

func TestTaxonomyTranslationsMigrationPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 76)
	fixture := seedTaxonomyTranslationMigration(t, conn)

	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 77))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 077: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	assertTaxonomyMigrationPreserved(t, conn, fixture)
	assertTaxonomyTranslationSchema(t, conn)
	assertCategoryTranslationConstraints(t, conn)
	assertSubcategoryTranslationConstraints(t, conn)
	assertTaxonomyIconKeys(t, conn)
}

func seedTaxonomyTranslationMigration(t *testing.T, conn *pgx.Conn) taxonomyMigrationFixture {
	t.Helper()
	ctx := context.Background()
	categorySpecs := []struct {
		audience string
		name     string
	}{
		{"INDIVIDUAL", "ÉPICERIE"},
		{"INDIVIDUAL", "BIÈRES"},
		{"INDIVIDUAL", "BOISSONS"},
		{"INDIVIDUAL", "FRUITS + LÉGUMES"},
		{"INDIVIDUAL", "SPIRITUEUX"},
		{"INDIVIDUAL", "VIN"},
		{"INDIVIDUAL", "PRODUITS LAITIERS"},
		{"INDIVIDUAL", "BOUCHERIE"},
		{"INDIVIDUAL", "ENTRETIEN ET NETTOYAGE"},
		{"INDIVIDUAL", "CHARCUTERIE"},
		{"COMPANY", "FRUITS & LÉGUMES"},
	}
	categoryIDs := make([]int64, len(categorySpecs))
	for index, spec := range categorySpecs {
		if err := conn.QueryRow(ctx, `INSERT INTO categories(customer_type,name,active)
			VALUES($1,$2,TRUE) RETURNING id`, spec.audience, spec.name).Scan(&categoryIDs[index]); err != nil {
			t.Fatal(err)
		}
	}

	individualSubcategories := []string{
		"Farines, riz, pâtes et légumineuses", "Épices, condiments et bouillons",
		"Sauces, huiles et vinaigres", "Conserves, poissons et viandes", "Conserves végétales",
		"Bière blonde", "Bières sans alcool", "Eaux minérales", "Sodas & Boissons Gazeuses",
		"Thé froid", "Jus de Fruits", "Spiritueux divers", "Vins blancs", "Vins rouges",
		"Vins rosés", "Vins mousseux", "Fromages", "Laits, yoghurts et boissons lactées",
		"Beurres, margarines et crêmes", "Hygiène dentaire", "Entretien maison",
	}
	parents := []int{0, 0, 0, 0, 0, 1, 1, 2, 2, 2, 2, 4, 5, 5, 5, 5, 6, 6, 6, 8, 8}
	for index, name := range individualSubcategories {
		if _, err := conn.Exec(ctx, `INSERT INTO subcategories(customer_type,category_id,name,active)
			VALUES('INDIVIDUAL',$1,$2,TRUE)`, categoryIDs[parents[index]], name); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"LÉGUMES", "POMMES DE TERRE", "TOMATES"} {
		if _, err := conn.Exec(ctx, `INSERT INTO subcategories(customer_type,category_id,name,active)
			VALUES('COMPANY',$1,$2,TRUE)`, categoryIDs[10], name); err != nil {
			t.Fatal(err)
		}
	}

	var firstSubcategoryID, taxID int64
	if err := conn.QueryRow(ctx, `SELECT id FROM subcategories WHERE customer_type='INDIVIDUAL'
		ORDER BY id LIMIT 1`).Scan(&firstSubcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active)
		VALUES('Taxonomie 077',8.10,TRUE) RETURNING id`).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO products
		(reference,name,detail,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
		VALUES('TAXONOMY-077','Produit historique','Détail historique',$1,$2,1200,'PIECE',$3,0,TRUE)`,
		categoryIDs[0], firstSubcategoryID, taxID); err != nil {
		t.Fatal(err)
	}

	return taxonomyMigrationFixture{
		categories:       readTaxonomyRows(t, conn, "categories"),
		subcategories:    readTaxonomyRows(t, conn, "subcategories"),
		products:         readTableSnapshot(t, conn, "products"),
		publications:     readTableSnapshot(t, conn, "catalog_product_publications"),
		productCount:     countRows(t, conn, "products"),
		publicationCount: countRows(t, conn, "catalog_product_publications"),
	}
}

func readTableSnapshot(t *testing.T, conn *pgx.Conn, table string) string {
	t.Helper()
	var snapshot string
	query := fmt.Sprintf(`SELECT COALESCE(jsonb_agg(to_jsonb(item) ORDER BY item.id)::text,'[]')
		FROM %s AS item`, table)
	if err := conn.QueryRow(context.Background(), query).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func readTaxonomyRows(t *testing.T, conn *pgx.Conn, table string) []taxonomyRowSnapshot {
	t.Helper()
	parent := "NULL::BIGINT"
	if table == "subcategories" {
		parent = "category_id"
	}
	rows, err := conn.Query(context.Background(), fmt.Sprintf(`SELECT id,%s,name,customer_type::text,display_order,active
		FROM %s ORDER BY id`, parent, table))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := make([]taxonomyRowSnapshot, 0)
	for rows.Next() {
		var row taxonomyRowSnapshot
		if err := rows.Scan(&row.ID, &row.ParentID, &row.Name, &row.CustomerType, &row.DisplayOrder, &row.Active); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func countRows(t *testing.T, conn *pgx.Conn, table string) int {
	t.Helper()
	var count int
	if err := conn.QueryRow(context.Background(), "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertTaxonomyMigrationPreserved(t *testing.T, conn *pgx.Conn, before taxonomyMigrationFixture) {
	t.Helper()
	afterCategories := readTaxonomyRows(t, conn, "categories")
	afterSubcategories := readTaxonomyRows(t, conn, "subcategories")
	if len(afterCategories) != 11 || !reflect.DeepEqual(afterCategories, before.categories) {
		t.Fatalf("Category rows changed: count=%d", len(afterCategories))
	}
	if len(afterSubcategories) != 24 || !reflect.DeepEqual(afterSubcategories, before.subcategories) {
		t.Fatalf("Subcategory rows changed: count=%d", len(afterSubcategories))
	}
	if got := countRows(t, conn, "products"); got != before.productCount {
		t.Fatalf("Product count=%d want=%d", got, before.productCount)
	}
	if got := countRows(t, conn, "catalog_product_publications"); got != before.publicationCount {
		t.Fatalf("publication count=%d want=%d", got, before.publicationCount)
	}
	if got := readTableSnapshot(t, conn, "products"); got != before.products {
		t.Fatal("Product rows changed")
	}
	if got := readTableSnapshot(t, conn, "catalog_product_publications"); got != before.publications {
		t.Fatal("publication rows changed")
	}
	if got := countRows(t, conn, "category_translations"); got != 0 {
		t.Fatalf("Category translations created=%d", got)
	}
	if got := countRows(t, conn, "subcategory_translations"); got != 0 {
		t.Fatalf("Subcategory translations created=%d", got)
	}
}

func assertTaxonomyTranslationSchema(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	var applied int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations
		WHERE version='077_add_taxonomy_translations'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 077 application count=%d err=%v", applied, err)
	}
	for _, table := range []string{"category_translations", "subcategory_translations"} {
		var requiredColumns int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema='public' AND table_name=$1 AND is_nullable='NO'
			  AND column_name = ANY($2)`, table,
			[]string{map[string]string{"category_translations": "category_id", "subcategory_translations": "subcategory_id"}[table], "language", "name", "created_at", "updated_at"}).Scan(&requiredColumns); err != nil || requiredColumns != 5 {
			t.Fatalf("%s required columns=%d err=%v", table, requiredColumns, err)
		}
	}
}

func assertCategoryTranslationConstraints(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	first := createTranslationCategory(t, conn, "Translation category A")
	second := createTranslationCategory(t, conn, "Translation category B")
	assertTranslationLanguages(t, conn, "category_translations", "category_id", first)
	if _, err := conn.Exec(context.Background(), `INSERT INTO category_translations(category_id,language,name)
		VALUES($1,'de','Nom accentué de')`, second); err != nil {
		t.Fatalf("same translated name for another Category rejected: %v", err)
	}
	assertTranslationRejected(t, conn, "duplicate Category language", "23505", "category_translations_pkey",
		`INSERT INTO category_translations(category_id,language,name) VALUES($1,'de','Anders')`, first)
	assertTranslationNameRules(t, conn, "category_translations", "category_id", first)
	assertTranslationRejected(t, conn, "unknown Category", "23503", "fk_category_translation_category",
		`INSERT INTO category_translations(category_id,language,name) VALUES($1,'de','Unbekannt')`, int64(9223372036854775807))
	assertTranslationTimestamps(t, conn, "category_translations", "category_id", first)
	assertParentUpdateRestricted(t, conn, "categories", first, "fk_category_translation_category")
	if _, err := conn.Exec(context.Background(), `DELETE FROM categories WHERE id=$1`, first); err != nil {
		t.Fatal(err)
	}
	if got := translationCount(t, conn, "category_translations", "category_id", first); got != 0 {
		t.Fatalf("Category translations after cascade=%d", got)
	}
}

func assertSubcategoryTranslationConstraints(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	parent := createTranslationCategory(t, conn, "Translation parent")
	first := createTranslationSubcategory(t, conn, parent, "Translation subcategory A")
	second := createTranslationSubcategory(t, conn, parent, "Translation subcategory B")
	assertTranslationLanguages(t, conn, "subcategory_translations", "subcategory_id", first)
	if _, err := conn.Exec(context.Background(), `INSERT INTO subcategory_translations(subcategory_id,language,name)
		VALUES($1,'de','Nom accentué de')`, second); err != nil {
		t.Fatalf("same translated name for another Subcategory rejected: %v", err)
	}
	assertTranslationRejected(t, conn, "duplicate Subcategory language", "23505", "subcategory_translations_pkey",
		`INSERT INTO subcategory_translations(subcategory_id,language,name) VALUES($1,'de','Anders')`, first)
	assertTranslationNameRules(t, conn, "subcategory_translations", "subcategory_id", first)
	assertTranslationRejected(t, conn, "unknown Subcategory", "23503", "fk_subcategory_translation_subcategory",
		`INSERT INTO subcategory_translations(subcategory_id,language,name) VALUES($1,'de','Unbekannt')`, int64(9223372036854775807))
	assertTranslationTimestamps(t, conn, "subcategory_translations", "subcategory_id", first)
	assertParentUpdateRestricted(t, conn, "subcategories", first, "fk_subcategory_translation_subcategory")
	if _, err := conn.Exec(context.Background(), `DELETE FROM subcategories WHERE id=$1`, first); err != nil {
		t.Fatal(err)
	}
	if got := translationCount(t, conn, "subcategory_translations", "subcategory_id", first); got != 0 {
		t.Fatalf("Subcategory translations after cascade=%d", got)
	}
}

func assertTranslationLanguages(t *testing.T, conn *pgx.Conn, table, idColumn string, id int64) {
	t.Helper()
	for _, language := range []string{"de", "it", "en"} {
		if _, err := conn.Exec(context.Background(), fmt.Sprintf(`INSERT INTO %s(%s,language,name)
			VALUES($1,$2,$3)`, table, idColumn), id, language, "Nom accentué "+language); err != nil {
			t.Fatalf("%s language %s rejected: %v", table, language, err)
		}
	}
	constraint := "chk_category_translation_language"
	if table == "subcategory_translations" {
		constraint = "chk_subcategory_translation_language"
	}
	for _, language := range []string{"fr", "", "es"} {
		assertTranslationRejected(t, conn, table+" language "+language, "23514", constraint,
			fmt.Sprintf(`INSERT INTO %s(%s,language,name) VALUES($1,$2,'Nom')`, table, idColumn), id, language)
	}
}

func assertTranslationNameRules(t *testing.T, conn *pgx.Conn, table, idColumn string, id int64) {
	t.Helper()
	constraint := "chk_category_translation_name_normalized"
	if table == "subcategory_translations" {
		constraint = "chk_subcategory_translation_name_normalized"
	}
	for index, name := range []string{"", " nom", "nom "} {
		assertTranslationRejected(t, conn, fmt.Sprintf("%s invalid name %d", table, index), "23514", constraint,
			fmt.Sprintf(`UPDATE %s SET name=$2 WHERE %s=$1 AND language='en'`, table, idColumn), id, name)
	}
}

func assertTranslationTimestamps(t *testing.T, conn *pgx.Conn, table, idColumn string, id int64) {
	t.Helper()
	var createdAt, updatedAt time.Time
	if err := conn.QueryRow(context.Background(), fmt.Sprintf(`SELECT created_at,updated_at FROM %s
		WHERE %s=$1 AND language='de'`, table, idColumn), id).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdAt.IsZero() || updatedAt.IsZero() {
		t.Fatalf("%s timestamps missing", table)
	}
}

func assertParentUpdateRestricted(t *testing.T, conn *pgx.Conn, table string, id int64, constraint string) {
	t.Helper()
	assertTranslationRejected(t, conn, table+" PK update", "23503", constraint,
		fmt.Sprintf(`UPDATE %s SET id=id+1000000 WHERE id=$1`, table), id)
}

func assertTaxonomyIconKeys(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	want := map[string]string{
		"ÉPICERIE": "grocery", "BIÈRES": "beer", "BOISSONS": "drinks",
		"FRUITS + LÉGUMES": "produce", "FRUITS & LÉGUMES": "produce",
		"SPIRITUEUX": "spirits", "VIN": "wine", "PRODUITS LAITIERS": "dairy",
		"BOUCHERIE": "butcher", "ENTRETIEN ET NETTOYAGE": "cleaning", "CHARCUTERIE": "charcuterie",
	}
	rows, err := conn.Query(context.Background(), `SELECT name,icon_key FROM categories ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var name, iconKey string
		if err := rows.Scan(&name, &iconKey); err != nil {
			t.Fatal(err)
		}
		if expected, ok := want[name]; ok {
			seen++
			if iconKey != expected {
				t.Fatalf("Category %q icon_key=%q want=%q", name, iconKey, expected)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("mapped Category icons=%d want=%d", seen, len(want))
	}
	var genericID int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO categories(customer_type,name,active)
		VALUES('COMPANY','Unknown icon Category',TRUE) RETURNING id`).Scan(&genericID); err != nil {
		t.Fatal(err)
	}
	var generic string
	if err := conn.QueryRow(context.Background(), `SELECT icon_key FROM categories WHERE id=$1`, genericID).Scan(&generic); err != nil || generic != "generic-category" {
		t.Fatalf("generic icon=%q err=%v", generic, err)
	}
	for index, value := range []any{nil, "", " icon", "Icon", "icon.svg"} {
		assertTranslationRejected(t, conn, fmt.Sprintf("invalid icon_key %d", index), expectedIconErrorCode(value), expectedIconConstraint(value),
			`UPDATE categories SET icon_key=$2 WHERE id=$1`, genericID, value)
	}
}

func expectedIconErrorCode(value any) string {
	if value == nil {
		return "23502"
	}
	return "23514"
}

func expectedIconConstraint(value any) string {
	if value == nil {
		return ""
	}
	return "chk_categories_icon_key_normalized"
}

func createTranslationCategory(t *testing.T, conn *pgx.Conn, name string) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO categories(customer_type,name,active)
		VALUES('COMPANY',$1,TRUE) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func createTranslationSubcategory(t *testing.T, conn *pgx.Conn, categoryID int64, name string) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO subcategories(customer_type,category_id,name,active)
		VALUES('COMPANY',$1,$2,TRUE) RETURNING id`, categoryID, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func translationCount(t *testing.T, conn *pgx.Conn, table, idColumn string, id int64) int {
	t.Helper()
	var count int
	if err := conn.QueryRow(context.Background(), fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s=$1`, table, idColumn), id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertTranslationRejected(t *testing.T, conn *pgx.Conn, name, code, constraint, statement string, arguments ...any) {
	t.Helper()
	_, err := conn.Exec(context.Background(), statement, arguments...)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || (constraint != "" && pgErr.ConstraintName != constraint) {
		t.Fatalf("%s: expected %s/%s, got %v", name, code, constraint, err)
	}
}
