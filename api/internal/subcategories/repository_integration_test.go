package subcategories_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestSubcategoryRepositoryPostgreSQL(t *testing.T) {
	pool, marker, activeParent, inactiveParent, otherParent := subcategoryPool(t)
	ctx := context.Background()
	repo := subcategories.NewRepository(pool)
	createResults := make(chan error, 2)
	createStart := make(chan struct{})
	for _, name := range []string{marker + " Concurrent", marker + " concurrent"} {
		go func(name string) {
			<-createStart
			_, createErr := repo.Create(ctx, catalogaudience.Individual, activeParent, name, true)
			createResults <- createErr
		}(name)
	}
	close(createStart)
	createSuccesses, createConflicts := 0, 0
	for range 2 {
		switch createErr := <-createResults; {
		case createErr == nil:
			createSuccesses++
		case errors.Is(createErr, subcategories.ErrSubcategoryNameConflict):
			createConflicts++
		default:
			t.Fatal(createErr)
		}
	}
	if createSuccesses != 1 || createConflicts != 1 {
		t.Fatalf("concurrent create success=%d conflict=%d", createSuccesses, createConflicts)
	}
	created, err := repo.Create(ctx, catalogaudience.Individual, activeParent, marker+" Alpha", true)
	if err != nil || !created.Active || created.CategoryID != activeParent || created.DisplayOrder <= 0 {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	if _, err = repo.Create(ctx, catalogaudience.Individual, activeParent, marker+" alpha", true); !errors.Is(err, subcategories.ErrSubcategoryNameConflict) {
		t.Fatalf("duplicate=%v", err)
	}
	if _, err = repo.Create(ctx, catalogaudience.Individual, inactiveParent, marker+" inactive", true); !errors.Is(err, subcategories.ErrParentCategoryInactive) {
		t.Fatalf("inactive parent=%v", err)
	}
	other, err := repo.Create(ctx, catalogaudience.Individual, otherParent, marker+" Alpha", false)
	if err != nil {
		t.Fatalf("same name other parent=%v", err)
	}
	moved, err := repo.Update(ctx, catalogaudience.Individual, created.ID, otherParent, marker+" Moved", false, created.UpdatedAt)
	if err != nil || moved.CategoryID != otherParent || moved.Active || !moved.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("move=%+v err=%v", moved, err)
	}
	if _, err = repo.Update(ctx, catalogaudience.Individual, created.ID, otherParent, marker+" stale", true, created.UpdatedAt); !errors.Is(err, subcategories.ErrStaleSubcategory) {
		t.Fatalf("stale=%v", err)
	}

	type outcome struct {
		value subcategories.Subcategory
		err   error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for i := range 2 {
		go func(i int) {
			ready.Done()
			<-start
			value, writeErr := repo.Update(ctx, catalogaudience.Individual, created.ID, otherParent, fmt.Sprintf("%s Race %d", marker, i), true, moved.UpdatedAt)
			results <- outcome{value, writeErr}
		}(i)
	}
	ready.Wait()
	close(start)
	successes, stale := 0, 0
	var winner subcategories.Subcategory
	for range 2 {
		result := <-results
		if result.err == nil {
			successes++
			winner = result.value
		} else if errors.Is(result.err, subcategories.ErrStaleSubcategory) {
			stale++
		} else {
			t.Fatal(result.err)
		}
	}
	if successes != 1 || stale != 1 || !winner.UpdatedAt.After(moved.UpdatedAt) {
		t.Fatalf("success=%d stale=%d", successes, stale)
	}

	used, err := repo.Create(ctx, catalogaudience.Individual, otherParent, marker+" Used", true)
	if err != nil {
		t.Fatal(err)
	}
	var taxID, productID int64
	if err = pool.QueryRow(ctx, `INSERT INTO tax_categories(name,rate,active) VALUES($1,8.10,TRUE) RETURNING id`, marker+" Tax").Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
        VALUES($1,$2,$3,$4,100,'PIECE',$5,0,TRUE) RETURNING id`, marker+"-PRODUCT", marker+" Product", otherParent, used.ID, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Update(ctx, catalogaudience.Individual, used.ID, activeParent, used.Name, used.Active, used.UpdatedAt); !errors.Is(err, subcategories.ErrSubcategoryInUse) {
		t.Fatalf("used move=%v", err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, used.ID, used.UpdatedAt); !errors.Is(err, subcategories.ErrSubcategoryInUse) {
		t.Fatalf("used delete=%v", err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, created.ID, winner.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, created.ID, winner.UpdatedAt); !errors.Is(err, subcategories.ErrSubcategoryNotFound) {
		t.Fatalf("not found=%v", err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, other.ID, other.UpdatedAt); err != nil {
		t.Fatal(err)
	}

	// Une FK prise par une écriture Product concurrente empêche la suppression
	// du parent jusqu'à la fin de sa transaction. Après rollback, le DELETE peut
	// gagner sans créer de Product orphelin ni modifier le Product existant.
	fkRace, err := repo.Create(ctx, catalogaudience.Individual, activeParent, marker+" FK Race", true)
	if err != nil {
		t.Fatal(err)
	}
	var originalCategoryID, originalSubcategoryID int64
	if err = pool.QueryRow(ctx, `SELECT category_id,subcategory_id FROM products WHERE id=$1`, productID).Scan(&originalCategoryID, &originalSubcategoryID); err != nil {
		t.Fatal(err)
	}
	productTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = productTx.Exec(ctx, `UPDATE products SET category_id=$2,subcategory_id=$3 WHERE id=$1`, productID, activeParent, fkRace.ID); err != nil {
		_ = productTx.Rollback(ctx)
		t.Fatal(err)
	}
	fkDelete := make(chan error, 1)
	go func() { fkDelete <- repo.Delete(ctx, catalogaudience.Individual, fkRace.ID, fkRace.UpdatedAt) }()
	time.Sleep(25 * time.Millisecond)
	if err = productTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-fkDelete; err != nil {
		t.Fatalf("delete after concurrent Product rollback=%v", err)
	}
	var finalCategoryID, finalSubcategoryID int64
	if err = pool.QueryRow(ctx, `SELECT category_id,subcategory_id FROM products WHERE id=$1`, productID).Scan(&finalCategoryID, &finalSubcategoryID); err != nil || finalCategoryID != originalCategoryID || finalSubcategoryID != originalSubcategoryID {
		t.Fatalf("Product changed after rollback: category=%d subcategory=%d err=%v", finalCategoryID, finalSubcategoryID, err)
	}

	deleteRace, err := repo.Create(ctx, catalogaudience.Individual, activeParent, marker+" Delete Race", true)
	if err != nil {
		t.Fatal(err)
	}
	deleteStart := make(chan struct{})
	deleteResults := make(chan error, 2)
	go func() {
		<-deleteStart
		_, writeErr := repo.Update(ctx, catalogaudience.Individual, deleteRace.ID, activeParent, marker+" Delete Race Updated", true, deleteRace.UpdatedAt)
		deleteResults <- writeErr
	}()
	go func() {
		<-deleteStart
		deleteResults <- repo.Delete(ctx, catalogaudience.Individual, deleteRace.ID, deleteRace.UpdatedAt)
	}()
	close(deleteStart)
	wins, expectedFailures := 0, 0
	for range 2 {
		raceErr := <-deleteResults
		switch {
		case raceErr == nil:
			wins++
		case errors.Is(raceErr, subcategories.ErrStaleSubcategory), errors.Is(raceErr, subcategories.ErrSubcategoryNotFound):
			expectedFailures++
		default:
			t.Fatal(raceErr)
		}
	}
	if wins != 1 || expectedFailures != 1 {
		t.Fatalf("delete/update wins=%d failures=%d", wins, expectedFailures)
	}
}

func TestSubcategoryRepositoryPreservesCreationOrderPostgreSQL(t *testing.T) {
	pool, marker, individualParent, _, _ := subcategoryPool(t)
	ctx := context.Background()
	repo := subcategories.NewRepository(pool)
	var companyParent int64
	if err := pool.QueryRow(ctx, `INSERT INTO categories(customer_type,name,active) VALUES('COMPANY',$1,TRUE) RETURNING id`, marker+" company parent").Scan(&companyParent); err != nil {
		t.Fatal(err)
	}

	first, err := repo.Create(ctx, catalogaudience.Individual, individualParent, marker+" B-Test", true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.Create(ctx, catalogaudience.Individual, individualParent, marker+" A-Test", true)
	if err != nil {
		t.Fatal(err)
	}
	company, err := repo.Create(ctx, catalogaudience.Company, companyParent, marker+" Company", true)
	if err != nil {
		t.Fatal(err)
	}
	if second.DisplayOrder != first.DisplayOrder+1 || company.DisplayOrder <= 0 {
		t.Fatalf("append/audience/parent display orders=%d/%d/%d", first.DisplayOrder, second.DisplayOrder, company.DisplayOrder)
	}

	assertSubcategoryOrder(t, repo, catalogaudience.Individual, []int64{first.ID, second.ID})
	assertSubcategoryOrder(t, repo, catalogaudience.Company, []int64{company.ID})

	first, err = repo.Update(ctx, catalogaudience.Individual, first.ID, individualParent, marker+" Z-Test", false, first.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	if first.DisplayOrder+1 != second.DisplayOrder {
		t.Fatalf("rename/toggle changed display order=%d/%d", first.DisplayOrder, second.DisplayOrder)
	}
	assertSubcategoryOrder(t, repo, catalogaudience.Individual, []int64{first.ID, second.ID})

	first, err = repo.Update(ctx, catalogaudience.Individual, first.ID, individualParent, first.Name, true, first.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	assertSubcategoryOrder(t, repo, catalogaudience.Individual, []int64{first.ID, second.ID})

	if err = repo.Delete(ctx, catalogaudience.Individual, first.ID, first.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	assertSubcategoryOrder(t, repo, catalogaudience.Individual, []int64{second.ID})
}

func assertSubcategoryOrder(t *testing.T, repo *subcategories.Repository, audience catalogaudience.Audience, expected []int64) {
	t.Helper()
	values, err := repo.List(context.Background(), audience)
	if err != nil {
		t.Fatal(err)
	}
	wanted := make(map[int64]struct{}, len(expected))
	for _, id := range expected {
		wanted[id] = struct{}{}
	}
	actual := make([]int64, 0, len(expected))
	for _, value := range values {
		if _, ok := wanted[value.ID]; ok {
			actual = append(actual, value.ID)
		}
	}
	if fmt.Sprint(actual) != fmt.Sprint(expected) {
		t.Fatalf("creation order=%v, want %v", actual, expected)
	}
}

func subcategoryPool(t *testing.T) (*pgxpool.Pool, string, int64, int64, int64) {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement configuration impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "subcategories", "../../migrations")
	cfg.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	marker := fmt.Sprintf("B6SUB%d", time.Now().UnixNano())
	var active, inactive, other int64
	for _, row := range []struct {
		name   string
		active bool
		id     *int64
	}{{marker + " parent active", true, &active}, {marker + " parent inactive", false, &inactive}, {marker + " parent other", true, &other}} {
		if err = pool.QueryRow(context.Background(), `INSERT INTO categories(name,active) VALUES($1,$2) RETURNING id`, row.name, row.active).Scan(row.id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE reference=$1`, marker+"-PRODUCT")
		_, _ = pool.Exec(ctx, `DELETE FROM subcategories WHERE name LIKE $1`, marker+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM categories WHERE name LIKE $1`, marker+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM tax_categories WHERE name=$1`, marker+" Tax")
		pool.Close()
	})
	return pool, marker, active, inactive, other
}
