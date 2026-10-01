package migrations_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/migrations"
	"github.com/jackc/pgx/v5"
)

type expectedTaxonomyTranslation struct {
	audience string
	parentFR string
	fr       string
	de       string
	it       string
	en       string
}

var expectedCategoryTranslations = []expectedTaxonomyTranslation{
	{audience: "INDIVIDUAL", fr: "ÉPICERIE", de: "Lebensmittel", it: "Alimentari", en: "Groceries"},
	{audience: "INDIVIDUAL", fr: "BIÈRES", de: "Biere", it: "Birre", en: "Beer"},
	{audience: "INDIVIDUAL", fr: "BOISSONS", de: "Getränke", it: "Bevande", en: "Beverages"},
	{audience: "INDIVIDUAL", fr: "FRUITS + LÉGUMES", de: "Obst + Gemüse", it: "Frutta + verdura", en: "Fruit + vegetables"},
	{audience: "INDIVIDUAL", fr: "SPIRITUEUX", de: "Spirituosen", it: "Distillati", en: "Spirits"},
	{audience: "INDIVIDUAL", fr: "VIN", de: "Wein", it: "Vino", en: "Wine"},
	{audience: "INDIVIDUAL", fr: "PRODUITS LAITIERS", de: "Milchprodukte", it: "Latticini", en: "Dairy products"},
	{audience: "INDIVIDUAL", fr: "BOUCHERIE", de: "Metzgerei", it: "Macelleria", en: "Meat"},
	{audience: "INDIVIDUAL", fr: "ENTRETIEN ET NETTOYAGE", de: "Haushalt & Reinigung", it: "Casa e pulizia", en: "Household & cleaning"},
	{audience: "INDIVIDUAL", fr: "CHARCUTERIE", de: "Wurstwaren", it: "Salumi", en: "Cold cuts"},
	{audience: "COMPANY", fr: "FRUITS & LÉGUMES", de: "Obst & Gemüse", it: "Frutta e verdura", en: "Fruit & vegetables"},
}

var expectedSubcategoryTranslations = []expectedTaxonomyTranslation{
	{audience: "INDIVIDUAL", parentFR: "ÉPICERIE", fr: "Farines, riz, pâtes et légumineuses", de: "Mehl, Reis, Teigwaren & Hülsenfrüchte", it: "Farine, riso, pasta e legumi", en: "Flour, rice, pasta & pulses"},
	{audience: "INDIVIDUAL", parentFR: "ÉPICERIE", fr: "Épices, condiments et bouillons", de: "Gewürze, Würzmittel & Bouillon", it: "Spezie, condimenti e brodi", en: "Spices, condiments & stock"},
	{audience: "INDIVIDUAL", parentFR: "ÉPICERIE", fr: "Sauces, huiles et vinaigres", de: "Saucen, Öle & Essig", it: "Salse, oli e aceti", en: "Sauces, oils & vinegars"},
	{audience: "INDIVIDUAL", parentFR: "ÉPICERIE", fr: "Conserves, poissons et viandes", de: "Fisch- & Fleischkonserven", it: "Conserve di pesce e carne", en: "Canned fish & meat"},
	{audience: "INDIVIDUAL", parentFR: "ÉPICERIE", fr: "Conserves végétales", de: "Gemüsekonserven", it: "Conserve vegetali", en: "Canned vegetables"},
	{audience: "INDIVIDUAL", parentFR: "BOISSONS", fr: "Eaux minérales", de: "Mineralwasser", it: "Acque minerali", en: "Mineral water"},
	{audience: "INDIVIDUAL", parentFR: "BOISSONS", fr: "Sodas & Boissons Gazeuses", de: "Limonaden & kohlensäurehaltige Getränke", it: "Bibite e bevande gassate", en: "Sodas & carbonated drinks"},
	{audience: "INDIVIDUAL", parentFR: "BOISSONS", fr: "Thé froid", de: "Eistee", it: "Tè freddo", en: "Iced tea"},
	{audience: "INDIVIDUAL", parentFR: "BOISSONS", fr: "Jus de Fruits", de: "Fruchtsäfte", it: "Succhi di frutta", en: "Fruit juices"},
	{audience: "INDIVIDUAL", parentFR: "BIÈRES", fr: "Bière blonde", de: "Helles Bier", it: "Birra chiara", en: "Blonde beer"},
	{audience: "INDIVIDUAL", parentFR: "BIÈRES", fr: "Bières sans alcool", de: "Alkoholfreie Biere", it: "Birre analcoliche", en: "Alcohol-free beer"},
	{audience: "INDIVIDUAL", parentFR: "SPIRITUEUX", fr: "Spiritueux divers", de: "Diverse Spirituosen", it: "Distillati vari", en: "Other spirits"},
	{audience: "INDIVIDUAL", parentFR: "VIN", fr: "Vins blancs", de: "Weissweine", it: "Vini bianchi", en: "White wines"},
	{audience: "INDIVIDUAL", parentFR: "VIN", fr: "Vins rouges", de: "Rotweine", it: "Vini rossi", en: "Red wines"},
	{audience: "INDIVIDUAL", parentFR: "VIN", fr: "Vins rosés", de: "Roséweine", it: "Vini rosati", en: "Rosé wines"},
	{audience: "INDIVIDUAL", parentFR: "VIN", fr: "Vins mousseux", de: "Schaumweine", it: "Vini spumanti", en: "Sparkling wines"},
	{audience: "INDIVIDUAL", parentFR: "PRODUITS LAITIERS", fr: "Fromages", de: "Käse", it: "Formaggi", en: "Cheese"},
	{audience: "INDIVIDUAL", parentFR: "PRODUITS LAITIERS", fr: "Laits, yoghurts et boissons lactées", de: "Milch, Joghurts & Milchgetränke", it: "Latte, yogurt e bevande a base di latte", en: "Milk, yogurts & milk drinks"},
	{audience: "INDIVIDUAL", parentFR: "PRODUITS LAITIERS", fr: "Beurres, margarines et crêmes", de: "Butter, Margarine & Rahm", it: "Burro, margarina e panna", en: "Butter, margarine & cream"},
	{audience: "INDIVIDUAL", parentFR: "ENTRETIEN ET NETTOYAGE", fr: "Hygiène dentaire", de: "Zahnpflege", it: "Igiene orale", en: "Oral care"},
	{audience: "INDIVIDUAL", parentFR: "ENTRETIEN ET NETTOYAGE", fr: "Entretien maison", de: "Haushaltspflege", it: "Cura della casa", en: "Household care"},
	{audience: "COMPANY", parentFR: "FRUITS & LÉGUMES", fr: "LÉGUMES", de: "Gemüse", it: "Verdura", en: "Vegetables"},
	{audience: "COMPANY", parentFR: "FRUITS & LÉGUMES", fr: "POMMES DE TERRE", de: "Kartoffeln", it: "Patate", en: "Potatoes"},
	{audience: "COMPANY", parentFR: "FRUITS & LÉGUMES", fr: "TOMATES", de: "Tomaten", it: "Pomodori", en: "Tomatoes"},
}

func TestTaxonomyTranslationDataMigrationPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 76)
	fixture := seedTaxonomyTranslationMigration(t, conn)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 77)).Run(); err != nil {
		t.Fatal(err)
	}

	beforeCategories := readTaxonomyRows(t, conn, "categories")
	beforeSubcategories := readTaxonomyRows(t, conn, "subcategories")
	beforeProducts := readTableSnapshot(t, conn, "products")
	beforePublications := readTableSnapshot(t, conn, "catalog_product_publications")
	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 078: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	assertTaxonomyTranslationData(t, conn)
	if !reflect.DeepEqual(readTaxonomyRows(t, conn, "categories"), beforeCategories) ||
		!reflect.DeepEqual(readTaxonomyRows(t, conn, "subcategories"), beforeSubcategories) {
		t.Fatal("French taxonomy source rows changed")
	}
	if got := readTableSnapshot(t, conn, "products"); got != beforeProducts {
		t.Fatal("Product rows changed")
	}
	if got := readTableSnapshot(t, conn, "catalog_product_publications"); got != beforePublications {
		t.Fatal("publication rows changed")
	}
	if len(fixture.categories) != 11 || len(fixture.subcategories) != 24 {
		t.Fatal("representative taxonomy fixture changed")
	}
}

func TestTaxonomyTranslationDataMigrationAllowsEmptyFreshTaxonomy(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78)).Run(); err != nil {
		t.Fatalf("fresh schema migration: %v", err)
	}
	if countRows(t, conn, "category_translations") != 0 || countRows(t, conn, "subcategory_translations") != 0 {
		t.Fatal("fresh empty schema received translations")
	}
}

func TestTaxonomyTranslationDataMigrationRejectsInvalidSourcesAtomically(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*testing.T, *pgx.Conn)
		wantDetail string
	}{
		{
			name: "missing Category",
			mutate: func(t *testing.T, conn *pgx.Conn) {
				mustExecTaxonomy078(t, conn, `DELETE FROM categories WHERE customer_type='INDIVIDUAL' AND name='CHARCUTERIE'`)
			},
			wantDetail: "expected Category is missing",
		},
		{
			name: "ambiguous Category",
			mutate: func(t *testing.T, conn *pgx.Conn) {
				mustExecTaxonomy078(t, conn, `DELETE FROM categories WHERE customer_type='INDIVIDUAL' AND name='BOUCHERIE'`)
				mustExecTaxonomy078(t, conn, `DROP INDEX categories_name_ci_uidx`)
				mustExecTaxonomy078(t, conn, `INSERT INTO categories(customer_type,name,active) VALUES('INDIVIDUAL','CHARCUTERIE',TRUE)`)
			},
			wantDetail: "ambiguous expected Category",
		},
		{
			name: "missing Subcategory",
			mutate: func(t *testing.T, conn *pgx.Conn) {
				mustExecTaxonomy078(t, conn, `DELETE FROM subcategories WHERE customer_type='COMPANY' AND name='TOMATES'`)
			},
			wantDetail: "expected Subcategory is missing",
		},
		{
			name: "wrong Subcategory parent",
			mutate: func(t *testing.T, conn *pgx.Conn) {
				mustExecTaxonomy078(t, conn, `UPDATE subcategories
					SET category_id=(SELECT id FROM categories WHERE customer_type='INDIVIDUAL' AND name='BOISSONS')
					WHERE customer_type='INDIVIDUAL' AND name='Bière blonde'`)
			},
			wantDetail: "expected Subcategory has the wrong parent",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			conn, _ := claimsMigrationDatabase(t)
			runCreditMigrationsThrough(t, conn, 76)
			seedTaxonomyTranslationMigration(t, conn)
			if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 77)).Run(); err != nil {
				t.Fatal(err)
			}
			test.mutate(t, conn)
			err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 78)).Run()
			if err == nil || !strings.Contains(err.Error(), test.wantDetail) {
				t.Fatalf("migration error=%v want detail %q", err, test.wantDetail)
			}
			assertTaxonomy078RolledBack(t, conn)
		})
	}
}

func assertTaxonomyTranslationData(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	if got := countRows(t, conn, "category_translations"); got != 33 {
		t.Fatalf("Category translations=%d want=33", got)
	}
	if got := countRows(t, conn, "subcategory_translations"); got != 72 {
		t.Fatalf("Subcategory translations=%d want=72", got)
	}
	var total int
	if err := conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM category_translations) +
		(SELECT COUNT(*) FROM subcategory_translations)`).Scan(&total); err != nil || total != 105 {
		t.Fatalf("total translations=%d want=105 err=%v", total, err)
	}
	assertExpectedTaxonomyTranslations(t, conn, "category_translations", expectedCategoryTranslations)
	assertExpectedTaxonomyTranslations(t, conn, "subcategory_translations", expectedSubcategoryTranslations)
	var invalid int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM (
		SELECT language,name FROM category_translations
		UNION ALL SELECT language,name FROM subcategory_translations
	) AS translation WHERE language NOT IN ('de','it','en') OR name='' OR name<>BTRIM(name) OR LENGTH(name)>255`).Scan(&invalid); err != nil || invalid != 0 {
		t.Fatalf("invalid translations=%d err=%v", invalid, err)
	}
	var coldCuts int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*)
		FROM category_translations AS translation
		JOIN categories AS category ON category.id=translation.category_id
		WHERE category.customer_type='INDIVIDUAL' AND category.name='CHARCUTERIE'
		  AND translation.language='en' AND translation.name='Cold cuts'`).Scan(&coldCuts); err != nil || coldCuts != 1 {
		t.Fatalf("CHARCUTERIE Cold cuts count=%d err=%v", coldCuts, err)
	}
}

func assertExpectedTaxonomyTranslations(t *testing.T, conn *pgx.Conn, table string, expected []expectedTaxonomyTranslation) {
	t.Helper()
	for _, item := range expected {
		for language, want := range map[string]string{"de": item.de, "it": item.it, "en": item.en} {
			var got string
			var err error
			if table == "category_translations" {
				err = conn.QueryRow(context.Background(), `SELECT translation.name
					FROM category_translations AS translation
					JOIN categories AS category ON category.id=translation.category_id
					WHERE category.customer_type=$1 AND category.name=$2 AND translation.language=$3`,
					item.audience, item.fr, language).Scan(&got)
			} else {
				err = conn.QueryRow(context.Background(), `SELECT translation.name
					FROM subcategory_translations AS translation
					JOIN subcategories AS subcategory ON subcategory.id=translation.subcategory_id
					JOIN categories AS parent ON parent.id=subcategory.category_id
					WHERE subcategory.customer_type=$1 AND parent.name=$2
					  AND subcategory.name=$3 AND translation.language=$4`,
					item.audience, item.parentFR, item.fr, language).Scan(&got)
			}
			if err != nil || got != want {
				t.Fatalf("%s %s/%s/%s=%q want=%q err=%v", table, item.audience, item.fr, language, got, want, err)
			}
		}
	}
}

func assertTaxonomy078RolledBack(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	if countRows(t, conn, "category_translations") != 0 || countRows(t, conn, "subcategory_translations") != 0 {
		t.Fatal("failed migration left partial translations")
	}
	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations
		WHERE version='078_load_taxonomy_translations'`).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("failed migration application count=%d err=%v", applied, err)
	}
}

func mustExecTaxonomy078(t *testing.T, conn *pgx.Conn, statement string) {
	t.Helper()
	if _, err := conn.Exec(context.Background(), statement); err != nil {
		t.Fatal(err)
	}
}
