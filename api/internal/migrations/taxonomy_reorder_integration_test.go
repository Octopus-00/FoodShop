package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/catalog"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/subcategories"

	"github.com/jackc/pgx/v5"
)

// Les transactions concurrentes sont ordonnées par barrières pour prouver que le réordonnancement
// reste une permutation complète, sans rang dupliqué ni état intermédiaire visible.
func TestTaxonomyReorderRepositoriesPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 70)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	categoryRepository := categories.NewRepository(conn)
	subcategoryRepository := subcategories.NewRepository(conn)

	if _, err := categoryRepository.Create(ctx, catalogaudience.Company, fmt.Sprintf("B2-%d-Company", stamp), true); err != nil {
		t.Fatal(err)
	}
	companyBefore, err := categoryRepository.List(ctx, catalogaudience.Company)
	if err != nil {
		t.Fatal(err)
	}
	a, err := categoryRepository.Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-A", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := categoryRepository.Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-B", stamp), false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := categoryRepository.Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-C", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	all, err := categoryRepository.List(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	requested := append([]int64{c.ID, b.ID, a.ID}, excludingCategoryIDs(all, a.ID, b.ID, c.ID)...)
	reordered, err := categoryRepository.Reorder(ctx, catalogaudience.Individual, requested)
	if err != nil {
		t.Fatal(err)
	}
	assertCategorySequence(t, reordered, requested)
	if companyAfter, listErr := categoryRepository.List(ctx, catalogaudience.Company); listErr != nil || !reflect.DeepEqual(categoryIDs(companyAfter), categoryIDs(companyBefore)) {
		t.Fatalf("Company sequence changed: before=%v after=%v err=%v", categoryIDs(companyBefore), categoryIDs(companyAfter), listErr)
	}

	shop, err := catalog.NewRepository(conn).ListCategories(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	if positions := catalogCategoryPositions(shop, c.ID, b.ID, a.ID); positions[0] < 0 || positions[1] != -1 || positions[2] < 0 || positions[0] >= positions[2] {
		t.Fatalf("Shop active/inactive order positions C/B/A=%v", positions)
	}

	baseline := categoryIDs(reordered)
	for name, invalid := range map[string][]int64{
		"missing":        baseline[:len(baseline)-1],
		"extra unknown":  append(append([]int64(nil), baseline...), int64(9223372036854775000)),
		"wrong audience": append([]int64{companyBefore[0].ID}, baseline[1:]...),
	} {
		t.Run("category "+name, func(t *testing.T) {
			if _, reorderErr := categoryRepository.Reorder(ctx, catalogaudience.Individual, invalid); !errors.Is(reorderErr, categories.ErrCategoryOrderConflict) {
				t.Fatalf("error=%v", reorderErr)
			}
			got, listErr := categoryRepository.List(ctx, catalogaudience.Individual)
			if listErr != nil || !reflect.DeepEqual(categoryIDs(got), baseline) {
				t.Fatalf("partial mutation ids=%v err=%v", categoryIDs(got), listErr)
			}
		})
	}
	if same, sameErr := categoryRepository.Reorder(ctx, catalogaudience.Individual, baseline); sameErr != nil || !reflect.DeepEqual(categoryIDs(same), baseline) {
		t.Fatalf("same order failed: %v %v", categoryIDs(same), sameErr)
	}

	parent, err := categoryRepository.Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-Parent", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	otherParent, err := categoryRepository.Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-OtherParent", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	s1, err := subcategoryRepository.Create(ctx, catalogaudience.Individual, parent.ID, fmt.Sprintf("B2-%d-S1", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := subcategoryRepository.Create(ctx, catalogaudience.Individual, parent.ID, fmt.Sprintf("B2-%d-S2", stamp), false)
	if err != nil {
		t.Fatal(err)
	}
	s3, err := subcategoryRepository.Create(ctx, catalogaudience.Individual, parent.ID, fmt.Sprintf("B2-%d-S3", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	other, err := subcategoryRepository.Create(ctx, catalogaudience.Individual, otherParent.ID, fmt.Sprintf("B2-%d-Other", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	if single, reorderErr := subcategoryRepository.Reorder(ctx, catalogaudience.Individual, otherParent.ID, []int64{other.ID}); reorderErr != nil || !reflect.DeepEqual(subcategoryIDs(single), []int64{other.ID}) {
		t.Fatalf("single-item order=%v err=%v", subcategoryIDs(single), reorderErr)
	}
	subOrder := []int64{s3.ID, s2.ID, s1.ID}
	subs, err := subcategoryRepository.Reorder(ctx, catalogaudience.Individual, parent.ID, subOrder)
	if err != nil {
		t.Fatal(err)
	}
	assertSubcategorySequence(t, subs, subOrder)
	if _, err = subcategoryRepository.Reorder(ctx, catalogaudience.Individual, parent.ID, []int64{s3.ID, other.ID, s1.ID}); !errors.Is(err, subcategories.ErrSubcategoryOrderConflict) {
		t.Fatalf("wrong-parent error=%v", err)
	}
	if got, listErr := subcategoryRepository.Reorder(ctx, catalogaudience.Individual, parent.ID, subOrder); listErr != nil || !reflect.DeepEqual(subcategoryIDs(got), subOrder) {
		t.Fatalf("subcategory rollback/order=%v err=%v", subcategoryIDs(got), listErr)
	}
	shop, err = catalog.NewRepository(conn).ListCategories(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	if ids := catalogSubcategoryIDs(shop, parent.ID); !reflect.DeepEqual(ids, []int64{s3.ID, s1.ID}) {
		t.Fatalf("Shop subcategory active order=%v", ids)
	}

	currentCategories, err := categoryRepository.List(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	assertConcurrentCategoryReorders(t, conn, categoryIDs(currentCategories))
	assertConcurrentSubcategoryReorders(t, conn, parent.ID, subOrder)
	assertConcurrentCategoryCreate(t, conn, stamp)
	assertConcurrentSubcategoryCreateAndMove(t, conn, stamp, parent.ID, otherParent.ID)
	assertConcurrentDeletes(t, conn, stamp, otherParent.ID)
}

func assertConcurrentCategoryReorders(t *testing.T, first *pgx.Conn, order []int64) {
	t.Helper()
	ctx := context.Background()
	second, err := pgx.Connect(ctx, first.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	reverse := append([]int64(nil), order...)
	for left, right := 0, len(reverse)-1; left < right; left, right = left+1, right-1 {
		reverse[left], reverse[right] = reverse[right], reverse[left]
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for index, connection := range []*pgx.Conn{first, second} {
		requested := order
		if index == 1 {
			requested = reverse
		}
		go func(connection *pgx.Conn, requested []int64) {
			<-start
			_, reorderErr := categories.NewRepository(connection).Reorder(ctx, catalogaudience.Individual, requested)
			results <- reorderErr
		}(connection, requested)
	}
	close(start)
	if err = <-results; err != nil {
		t.Fatal(err)
	}
	if err = <-results; err != nil {
		t.Fatal(err)
	}
	final, err := categories.NewRepository(first).List(ctx, catalogaudience.Individual)
	if err != nil || (!reflect.DeepEqual(categoryIDs(final), order) && !reflect.DeepEqual(categoryIDs(final), reverse)) {
		t.Fatalf("non-atomic concurrent Category order=%v err=%v", categoryIDs(final), err)
	}
}

func assertConcurrentSubcategoryReorders(t *testing.T, first *pgx.Conn, parentID int64, order []int64) {
	t.Helper()
	ctx := context.Background()
	second, err := pgx.Connect(ctx, first.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	reverse := []int64{order[2], order[1], order[0]}
	start := make(chan struct{})
	results := make(chan error, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for index, connection := range []*pgx.Conn{first, second} {
		requested := order
		if index == 1 {
			requested = reverse
		}
		go func(connection *pgx.Conn, requested []int64) {
			ready.Done()
			<-start
			_, reorderErr := subcategories.NewRepository(connection).Reorder(ctx, catalogaudience.Individual, parentID, requested)
			results <- reorderErr
		}(connection, requested)
	}
	ready.Wait()
	close(start)
	if err = <-results; err != nil {
		t.Fatal(err)
	}
	if err = <-results; err != nil {
		t.Fatal(err)
	}
	final, err := subcategories.NewRepository(first).Reorder(ctx, catalogaudience.Individual, parentID, order)
	if err != nil {
		t.Fatal(err)
	}
	assertSubcategorySequence(t, final, order)
}

func assertConcurrentCategoryCreate(t *testing.T, first *pgx.Conn, stamp int64) {
	t.Helper()
	ctx := context.Background()
	second, err := pgx.Connect(ctx, first.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	current, err := categories.NewRepository(first).List(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	order := categoryIDs(current)
	for left, right := 0, len(order)-1; left < right; left, right = left+1, right-1 {
		order[left], order[right] = order[right], order[left]
	}
	start := make(chan struct{})
	reorderResult := make(chan error, 1)
	createResult := make(chan error, 1)
	go func() {
		<-start
		_, reorderErr := categories.NewRepository(first).Reorder(ctx, catalogaudience.Individual, order)
		reorderResult <- reorderErr
	}()
	go func() {
		<-start
		_, createErr := categories.NewRepository(second).Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-ConcurrentCategory", stamp), true)
		createResult <- createErr
	}()
	close(start)
	if err = <-createResult; err != nil {
		t.Fatal(err)
	}
	if err = <-reorderResult; err != nil && !errors.Is(err, categories.ErrCategoryOrderConflict) {
		t.Fatal(err)
	}
	assertContiguousOrders(t, first, `SELECT display_order FROM categories WHERE customer_type='INDIVIDUAL' ORDER BY display_order,id`)
}

func assertConcurrentSubcategoryCreateAndMove(t *testing.T, first *pgx.Conn, stamp, sourceParentID, targetParentID int64) {
	t.Helper()
	ctx := context.Background()
	second, err := pgx.Connect(ctx, first.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	repository := subcategories.NewRepository(first)
	targetCurrent, err := loadParentSubcategories(ctx, first, targetParentID)
	if err != nil {
		t.Fatal(err)
	}
	targetOrder := subcategoryIDs(targetCurrent)
	for left, right := 0, len(targetOrder)-1; left < right; left, right = left+1, right-1 {
		targetOrder[left], targetOrder[right] = targetOrder[right], targetOrder[left]
	}
	start := make(chan struct{})
	reorderResult := make(chan error, 1)
	createResult := make(chan error, 1)
	go func() {
		<-start
		_, reorderErr := repository.Reorder(ctx, catalogaudience.Individual, targetParentID, targetOrder)
		reorderResult <- reorderErr
	}()
	go func() {
		<-start
		_, createErr := subcategories.NewRepository(second).Create(ctx, catalogaudience.Individual, targetParentID, fmt.Sprintf("B2-%d-ConcurrentSubcategory", stamp), true)
		createResult <- createErr
	}()
	close(start)
	if err = <-createResult; err != nil {
		t.Fatal(err)
	}
	if err = <-reorderResult; err != nil && !errors.Is(err, subcategories.ErrSubcategoryOrderConflict) {
		t.Fatal(err)
	}
	assertContiguousOrders(t, first, `SELECT display_order FROM subcategories WHERE customer_type='INDIVIDUAL' AND category_id=$1 ORDER BY display_order,id`, targetParentID)

	moving, err := repository.Create(ctx, catalogaudience.Individual, sourceParentID, fmt.Sprintf("B2-%d-Moving", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	targetCurrent, err = loadParentSubcategories(ctx, first, targetParentID)
	if err != nil {
		t.Fatal(err)
	}
	targetOrder = subcategoryIDs(targetCurrent)
	start = make(chan struct{})
	reorderResult = make(chan error, 1)
	moveResult := make(chan error, 1)
	go func() {
		<-start
		_, reorderErr := repository.Reorder(ctx, catalogaudience.Individual, targetParentID, targetOrder)
		reorderResult <- reorderErr
	}()
	go func() {
		<-start
		_, moveErr := subcategories.NewRepository(second).Update(ctx, catalogaudience.Individual, moving.ID, targetParentID, moving.Name, moving.Active, moving.UpdatedAt)
		moveResult <- moveErr
	}()
	close(start)
	if err = <-moveResult; err != nil {
		t.Fatal(err)
	}
	if err = <-reorderResult; err != nil && !errors.Is(err, subcategories.ErrSubcategoryOrderConflict) {
		t.Fatal(err)
	}
	assertContiguousOrders(t, first, `SELECT display_order FROM subcategories WHERE customer_type='INDIVIDUAL' AND category_id=$1 ORDER BY display_order,id`, targetParentID)

	// Même frontière lorsque le parent réordonné est la source du Move.
	sourceMoving, err := repository.Create(ctx, catalogaudience.Individual, sourceParentID, fmt.Sprintf("B2-%d-SourceMoving", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Create(ctx, catalogaudience.Individual, sourceParentID, fmt.Sprintf("B2-%d-SourceStable", stamp), true); err != nil {
		t.Fatal(err)
	}
	sourceCurrent, err := loadParentSubcategories(ctx, first, sourceParentID)
	if err != nil {
		t.Fatal(err)
	}
	sourceOrder := subcategoryIDs(sourceCurrent)
	for left, right := 0, len(sourceOrder)-1; left < right; left, right = left+1, right-1 {
		sourceOrder[left], sourceOrder[right] = sourceOrder[right], sourceOrder[left]
	}
	start = make(chan struct{})
	reorderResult = make(chan error, 1)
	moveResult = make(chan error, 1)
	go func() {
		<-start
		_, reorderErr := repository.Reorder(ctx, catalogaudience.Individual, sourceParentID, sourceOrder)
		reorderResult <- reorderErr
	}()
	go func() {
		<-start
		_, moveErr := subcategories.NewRepository(second).Update(ctx, catalogaudience.Individual, sourceMoving.ID, targetParentID, sourceMoving.Name, sourceMoving.Active, sourceMoving.UpdatedAt)
		moveResult <- moveErr
	}()
	close(start)
	if err = <-moveResult; err != nil {
		t.Fatal(err)
	}
	if err = <-reorderResult; err != nil && !errors.Is(err, subcategories.ErrSubcategoryOrderConflict) {
		t.Fatal(err)
	}
	assertUniquePositiveOrders(t, first, sourceParentID)
	assertUniquePositiveOrders(t, first, targetParentID)
}

func assertConcurrentDeletes(t *testing.T, first *pgx.Conn, stamp, parentID int64) {
	t.Helper()
	ctx := context.Background()
	second, err := pgx.Connect(ctx, first.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	categoryRepository := categories.NewRepository(first)
	deletedCategory, err := categoryRepository.Create(ctx, catalogaudience.Individual, fmt.Sprintf("B2-%d-DeleteCategory", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	current, err := categoryRepository.List(ctx, catalogaudience.Individual)
	if err != nil {
		t.Fatal(err)
	}
	order := categoryIDs(current)
	for left, right := 0, len(order)-1; left < right; left, right = left+1, right-1 {
		order[left], order[right] = order[right], order[left]
	}
	start := make(chan struct{})
	reorderResult := make(chan error, 1)
	deleteResult := make(chan error, 1)
	go func() {
		<-start
		_, reorderErr := categoryRepository.Reorder(ctx, catalogaudience.Individual, order)
		reorderResult <- reorderErr
	}()
	go func() {
		<-start
		deleteResult <- categories.NewRepository(second).Delete(ctx, catalogaudience.Individual, deletedCategory.ID, deletedCategory.UpdatedAt)
	}()
	close(start)
	if err = <-deleteResult; err != nil {
		t.Fatal(err)
	}
	if err = <-reorderResult; err != nil && !errors.Is(err, categories.ErrCategoryOrderConflict) {
		t.Fatal(err)
	}
	assertUniquePositiveCategoryOrders(t, first)

	subcategoryRepository := subcategories.NewRepository(first)
	deletedSubcategory, err := subcategoryRepository.Create(ctx, catalogaudience.Individual, parentID, fmt.Sprintf("B2-%d-DeleteSubcategory", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	subs, err := loadParentSubcategories(ctx, first, parentID)
	if err != nil {
		t.Fatal(err)
	}
	subOrder := subcategoryIDs(subs)
	for left, right := 0, len(subOrder)-1; left < right; left, right = left+1, right-1 {
		subOrder[left], subOrder[right] = subOrder[right], subOrder[left]
	}
	start = make(chan struct{})
	reorderResult = make(chan error, 1)
	deleteResult = make(chan error, 1)
	go func() {
		<-start
		_, reorderErr := subcategoryRepository.Reorder(ctx, catalogaudience.Individual, parentID, subOrder)
		reorderResult <- reorderErr
	}()
	go func() {
		<-start
		deleteResult <- subcategories.NewRepository(second).Delete(ctx, catalogaudience.Individual, deletedSubcategory.ID, deletedSubcategory.UpdatedAt)
	}()
	close(start)
	if err = <-deleteResult; err != nil {
		t.Fatal(err)
	}
	if err = <-reorderResult; err != nil && !errors.Is(err, subcategories.ErrSubcategoryOrderConflict) {
		t.Fatal(err)
	}
	assertUniquePositiveOrders(t, first, parentID)
}

func loadParentSubcategories(ctx context.Context, conn *pgx.Conn, parentID int64) ([]subcategories.Subcategory, error) {
	rows, err := conn.Query(ctx, `SELECT id,category_id,name,active,display_order,created_at,updated_at
		FROM subcategories WHERE customer_type='INDIVIDUAL' AND category_id=$1 ORDER BY display_order,id`, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]subcategories.Subcategory, 0)
	for rows.Next() {
		var value subcategories.Subcategory
		if err = rows.Scan(&value.ID, &value.CategoryID, &value.Name, &value.Active, &value.DisplayOrder, &value.CreatedAt, &value.UpdatedAt); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func assertContiguousOrders(t *testing.T, conn *pgx.Conn, query string, args ...any) {
	t.Helper()
	rows, err := conn.Query(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	position := 1
	for rows.Next() {
		var got int
		if err = rows.Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != position {
			t.Fatalf("display_order=%d want=%d", got, position)
		}
		position++
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func assertUniquePositiveOrders(t *testing.T, conn *pgx.Conn, parentID int64) {
	t.Helper()
	var total, distinct, nonPositive int
	err := conn.QueryRow(context.Background(), `SELECT COUNT(*),COUNT(DISTINCT display_order),
		COUNT(*) FILTER (WHERE display_order <= 0) FROM subcategories
		WHERE customer_type='INDIVIDUAL' AND category_id=$1`, parentID).Scan(&total, &distinct, &nonPositive)
	if err != nil || total != distinct || nonPositive != 0 {
		t.Fatalf("parent=%d total=%d distinct=%d nonPositive=%d err=%v", parentID, total, distinct, nonPositive, err)
	}
}

func assertUniquePositiveCategoryOrders(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	var total, distinct, nonPositive int
	err := conn.QueryRow(context.Background(), `SELECT COUNT(*),COUNT(DISTINCT display_order),
		COUNT(*) FILTER (WHERE display_order <= 0) FROM categories WHERE customer_type='INDIVIDUAL'`).Scan(&total, &distinct, &nonPositive)
	if err != nil || total != distinct || nonPositive != 0 {
		t.Fatalf("Categories total=%d distinct=%d nonPositive=%d err=%v", total, distinct, nonPositive, err)
	}
}

func categoryIDs(values []categories.Category) []int64 {
	ids := make([]int64, len(values))
	for index, value := range values {
		ids[index] = value.ID
	}
	return ids
}
func excludingCategoryIDs(values []categories.Category, excluded ...int64) []int64 {
	set := make(map[int64]struct{}, len(excluded))
	for _, id := range excluded {
		set[id] = struct{}{}
	}
	ids := make([]int64, 0, len(values)-len(excluded))
	for _, value := range values {
		if _, skip := set[value.ID]; !skip {
			ids = append(ids, value.ID)
		}
	}
	return ids
}
func subcategoryIDs(values []subcategories.Subcategory) []int64 {
	ids := make([]int64, len(values))
	for index, value := range values {
		ids[index] = value.ID
	}
	return ids
}
func assertCategorySequence(t *testing.T, values []categories.Category, want []int64) {
	t.Helper()
	if !reflect.DeepEqual(categoryIDs(values), want) {
		t.Fatalf("Category ids=%v want=%v", categoryIDs(values), want)
	}
	for index, value := range values {
		if value.DisplayOrder != index+1 {
			t.Fatalf("Category %d display_order=%d want=%d", value.ID, value.DisplayOrder, index+1)
		}
	}
}
func assertSubcategorySequence(t *testing.T, values []subcategories.Subcategory, want []int64) {
	t.Helper()
	if !reflect.DeepEqual(subcategoryIDs(values), want) {
		t.Fatalf("Subcategory ids=%v want=%v", subcategoryIDs(values), want)
	}
	for index, value := range values {
		if value.DisplayOrder != index+1 {
			t.Fatalf("Subcategory %d display_order=%d want=%d", value.ID, value.DisplayOrder, index+1)
		}
	}
}
func catalogCategoryPositions(values []catalog.Category, ids ...int64) []int {
	positions := make([]int, len(ids))
	for index := range positions {
		positions[index] = -1
	}
	for position, value := range values {
		for index, id := range ids {
			if value.ID == id {
				positions[index] = position
			}
		}
	}
	return positions
}
func catalogSubcategoryIDs(values []catalog.Category, categoryID int64) []int64 {
	for _, value := range values {
		if value.ID == categoryID {
			ids := make([]int64, len(value.Subcategories))
			for index, subcategory := range value.Subcategories {
				ids[index] = subcategory.ID
			}
			return ids
		}
	}
	return nil
}
