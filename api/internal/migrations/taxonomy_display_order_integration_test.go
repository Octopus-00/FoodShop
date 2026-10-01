package migrations_test

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"testing"
	"time"

	"foodshop/api/internal/catalog"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/subcategories"

	"github.com/jackc/pgx/v5"
)

func TestTaxonomyDisplayOrderMigrationPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 69)
	ctx := context.Background()
	stamp := time.Now().UnixNano()

	individualIDs := []int64{910010, 910020, 910030}
	individualNames := []string{"B Category", "A Category", "C Category"}
	for index, id := range individualIDs {
		active := index != 1
		if _, err := conn.Exec(ctx, `INSERT INTO categories(id,customer_type,name,active)
			VALUES($1,'INDIVIDUAL',$2,$3)`, id, fmt.Sprintf("E13-%d-%s", stamp, individualNames[index]), active); err != nil {
			t.Fatal(err)
		}
	}
	companyIDs := []int64{920010, 920020}
	for index, id := range companyIDs {
		if _, err := conn.Exec(ctx, `INSERT INTO categories(id,customer_type,name,active)
			VALUES($1,'COMPANY',$2,TRUE)`, id, fmt.Sprintf("E13-%d-Company-%d", stamp, index)); err != nil {
			t.Fatal(err)
		}
	}

	subcategoryIDs := []int64{930010, 930020, 930030}
	subcategoryNames := []string{"B Subcategory", "A Subcategory", "C Subcategory"}
	for index, id := range subcategoryIDs {
		active := index != 1
		if _, err := conn.Exec(ctx, `INSERT INTO subcategories(id,customer_type,category_id,name,active)
			VALUES($1,'INDIVIDUAL',$2,$3,$4)`, id, individualIDs[0], fmt.Sprintf("E13-%d-%s", stamp, subcategoryNames[index]), active); err != nil {
			t.Fatal(err)
		}
	}
	otherParentSubcategoryID := int64(940010)
	if _, err := conn.Exec(ctx, `INSERT INTO subcategories(id,customer_type,category_id,name,active)
		VALUES($1,'INDIVIDUAL',$2,$3,TRUE)`, otherParentSubcategoryID, individualIDs[2], fmt.Sprintf("E13-%d-Other", stamp)); err != nil {
		t.Fatal(err)
	}

	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 70))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate through 070: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	assertDisplayOrders(t, conn, "categories", "id", individualIDs, []int{1, 2, 3})
	assertDisplayOrders(t, conn, "categories", "id", companyIDs, []int{1, 2})
	assertDisplayOrders(t, conn, "subcategories", "id", subcategoryIDs, []int{1, 2, 3})
	assertDisplayOrders(t, conn, "subcategories", "id", []int64{otherParentSubcategoryID}, []int{1})
	assertTaxonomyDisplayOrderSchema(t, conn)
	assertAdminAndCatalogOrder(t, conn, individualIDs, subcategoryIDs)
	assertTaxonomyAppendMoveAndConcurrency(t, conn, stamp, individualIDs[0], individualIDs[2])
}

func assertDisplayOrders(t *testing.T, conn *pgx.Conn, table, idColumn string, ids []int64, want []int) {
	t.Helper()
	query := fmt.Sprintf(`SELECT display_order FROM %s WHERE %s=$1`, table, idColumn)
	got := make([]int, len(ids))
	for index, id := range ids {
		if err := conn.QueryRow(context.Background(), query, id).Scan(&got[index]); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s display orders=%v want=%v", table, got, want)
	}
}

func assertTaxonomyDisplayOrderSchema(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	var applied int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations
		WHERE version='070_add_taxonomy_display_order'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 070 application count=%d err=%v", applied, err)
	}
	for _, table := range []string{"categories", "subcategories"} {
		var nullable string
		if err := conn.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
			WHERE table_schema='public' AND table_name=$1 AND column_name='display_order'`, table).Scan(&nullable); err != nil || nullable != "NO" {
			t.Fatalf("%s display_order nullable=%q err=%v", table, nullable, err)
		}
	}
	if _, err := conn.Exec(ctx, `INSERT INTO categories(customer_type,name,active,display_order)
		VALUES('INDIVIDUAL','E13 invalid position',TRUE,0)`); err == nil {
		t.Fatal("zero Category display_order accepted")
	}
}

func assertTaxonomyAppendMoveAndConcurrency(t *testing.T, conn *pgx.Conn, stamp, parentID, otherParentID int64) {
	t.Helper()
	ctx := context.Background()
	var categoryOrder, subcategoryOrder int
	if err := conn.QueryRow(ctx, `INSERT INTO categories(customer_type,name,active)
		VALUES('INDIVIDUAL',$1,TRUE) RETURNING display_order`, fmt.Sprintf("E13-%d-Appended", stamp)).Scan(&categoryOrder); err != nil || categoryOrder != 4 {
		t.Fatalf("appended Category order=%d err=%v", categoryOrder, err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name,active)
		VALUES('INDIVIDUAL',$1,$2,TRUE) RETURNING display_order`, parentID, fmt.Sprintf("E13-%d-Appended-sub", stamp)).Scan(&subcategoryOrder); err != nil || subcategoryOrder != 4 {
		t.Fatalf("appended Subcategory order=%d err=%v", subcategoryOrder, err)
	}
	var movedOrder int
	if err := conn.QueryRow(ctx, `UPDATE subcategories SET category_id=$2 WHERE customer_type='INDIVIDUAL'
		AND category_id=$1 AND display_order=4 RETURNING display_order`, parentID, otherParentID).Scan(&movedOrder); err != nil || movedOrder != 2 {
		t.Fatalf("moved Subcategory order=%d err=%v", movedOrder, err)
	}

	second, err := pgx.Connect(ctx, conn.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	start := make(chan struct{})
	results := make(chan int, 2)
	errors := make(chan error, 2)
	for index, connection := range []*pgx.Conn{conn, second} {
		go func(index int, connection *pgx.Conn) {
			<-start
			created, err := categories.NewRepository(connection).Create(ctx, catalogaudience.Individual, fmt.Sprintf("E13-%d-Concurrent-%d", stamp, index), true)
			results <- created.DisplayOrder
			errors <- err
		}(index, connection)
	}
	close(start)
	orders := []int{<-results, <-results}
	for range 2 {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	sort.Ints(orders)
	if !reflect.DeepEqual(orders, []int{5, 6}) {
		t.Fatalf("concurrent Category display orders=%v", orders)
	}

	start = make(chan struct{})
	results = make(chan int, 2)
	errors = make(chan error, 2)
	for index, connection := range []*pgx.Conn{conn, second} {
		go func(index int, connection *pgx.Conn) {
			<-start
			created, err := subcategories.NewRepository(connection).Create(ctx, catalogaudience.Individual, parentID, fmt.Sprintf("E13-%d-Concurrent-sub-%d", stamp, index), true)
			results <- created.DisplayOrder
			errors <- err
		}(index, connection)
	}
	close(start)
	orders = []int{<-results, <-results}
	for range 2 {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	sort.Ints(orders)
	if !reflect.DeepEqual(orders, []int{4, 5}) {
		t.Fatalf("concurrent Subcategory display orders=%v", orders)
	}
}

func assertAdminAndCatalogOrder(t *testing.T, conn *pgx.Conn, categoryIDs, subcategoryIDs []int64) {
	t.Helper()
	ctx := context.Background()
	adminCategories, err := categories.NewRepository(conn).List(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	adminSubcategories, err := subcategories.NewRepository(conn).List(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	shopCategories, err := legacyCatalogCategoriesThrough070(ctx, conn, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}

	if got := selectedCategoryIDs(adminCategories, categoryIDs); !reflect.DeepEqual(got, categoryIDs) {
		t.Fatalf("Admin Category order=%v want=%v", got, categoryIDs)
	}
	if got := selectedSubcategoryIDs(adminSubcategories, subcategoryIDs); !reflect.DeepEqual(got, subcategoryIDs) {
		t.Fatalf("Admin Subcategory order=%v want=%v", got, subcategoryIDs)
	}
	visibleCategoryIDs := []int64{categoryIDs[0], categoryIDs[2]}
	if got := selectedCatalogCategoryIDs(shopCategories, categoryIDs); !reflect.DeepEqual(got, visibleCategoryIDs) {
		t.Fatalf("Shop Category order=%v want=%v", got, visibleCategoryIDs)
	}
	first := catalogCategoryByID(shopCategories, categoryIDs[0])
	if first == nil {
		t.Fatal("first Shop Category missing")
	}
	visibleSubcategoryIDs := []int64{subcategoryIDs[0], subcategoryIDs[2]}
	selectedSubcategories := make(map[int64]bool, len(subcategoryIDs))
	for _, id := range subcategoryIDs {
		selectedSubcategories[id] = true
	}
	gotSubcategories := make([]int64, 0, len(visibleSubcategoryIDs))
	for _, item := range first.Subcategories {
		if selectedSubcategories[item.ID] {
			gotSubcategories = append(gotSubcategories, item.ID)
		}
	}
	if !reflect.DeepEqual(gotSubcategories, visibleSubcategoryIDs) {
		t.Fatalf("Shop Subcategory order=%v want=%v", gotSubcategories, visibleSubcategoryIDs)
	}
}

// legacyCatalogCategoriesThrough070 vérifie l'ordre public produit par 070 sans
// appeler le Repository courant, qui suppose contractuellement le schéma 077.
func legacyCatalogCategoriesThrough070(ctx context.Context, conn *pgx.Conn, audience catalogaudience.Audience) ([]catalog.Category, error) {
	rows, err := conn.Query(ctx, `SELECT c.id,c.name,sc.id,sc.name
		FROM categories AS c
		LEFT JOIN subcategories AS sc ON sc.category_id=c.id
		 AND sc.customer_type=c.customer_type AND sc.active=TRUE
		WHERE c.customer_type=$1 AND c.active=TRUE
		ORDER BY c.display_order,c.id,sc.display_order NULLS LAST,sc.id NULLS LAST`, audience)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]catalog.Category, 0)
	for rows.Next() {
		var categoryID int64
		var categoryName string
		var subcategoryID *int64
		var subcategoryName *string
		if err := rows.Scan(&categoryID, &categoryName, &subcategoryID, &subcategoryName); err != nil {
			return nil, err
		}
		if len(values) == 0 || values[len(values)-1].ID != categoryID {
			values = append(values, catalog.Category{ID: categoryID, Name: categoryName, Subcategories: []catalog.Subcategory{}})
		}
		if subcategoryID != nil && subcategoryName != nil {
			last := &values[len(values)-1]
			last.Subcategories = append(last.Subcategories, catalog.Subcategory{ID: *subcategoryID, Name: *subcategoryName})
		}
	}
	return values, rows.Err()
}

func selectedCategoryIDs(values []categories.Category, selected []int64) []int64 {
	set := make(map[int64]bool, len(selected))
	for _, id := range selected {
		set[id] = true
	}
	result := make([]int64, 0, len(selected))
	for _, value := range values {
		if set[value.ID] {
			result = append(result, value.ID)
		}
	}
	return result
}

func selectedSubcategoryIDs(values []subcategories.Subcategory, selected []int64) []int64 {
	set := make(map[int64]bool, len(selected))
	for _, id := range selected {
		set[id] = true
	}
	result := make([]int64, 0, len(selected))
	for _, value := range values {
		if set[value.ID] {
			result = append(result, value.ID)
		}
	}
	return result
}

func selectedCatalogCategoryIDs(values []catalog.Category, selected []int64) []int64 {
	set := make(map[int64]bool, len(selected))
	for _, id := range selected {
		set[id] = true
	}
	result := make([]int64, 0, len(selected))
	for _, value := range values {
		if set[value.ID] {
			result = append(result, value.ID)
		}
	}
	return result
}

func catalogCategoryByID(values []catalog.Category, id int64) *catalog.Category {
	for index := range values {
		if values[index].ID == id {
			return &values[index]
		}
	}
	return nil
}
