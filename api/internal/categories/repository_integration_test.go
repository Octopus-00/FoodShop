package categories_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// Ces scénarios PostgreSQL exercent les contraintes et l'ordre persistant réels ; ils complètent
// les tests unitaires sans remplacer l'isolation opt-in de la base de test.
func TestCategoryRepositoryPostgreSQL(t *testing.T) {
	pool, marker := categoryPool(t)
	ctx := context.Background()
	repo := categories.NewRepository(pool)

	createResults := make(chan error, 2)
	createStart := make(chan struct{})
	for _, name := range []string{marker + " Concurrent", marker + " concurrent"} {
		go func(name string) {
			<-createStart
			_, createErr := repo.Create(ctx, catalogaudience.Individual, name, true)
			createResults <- createErr
		}(name)
	}
	close(createStart)
	createSuccesses, createConflicts := 0, 0
	for range 2 {
		switch createErr := <-createResults; {
		case createErr == nil:
			createSuccesses++
		case errors.Is(createErr, categories.ErrCategoryNameConflict):
			createConflicts++
		default:
			t.Fatal(createErr)
		}
	}
	if createSuccesses != 1 || createConflicts != 1 {
		t.Fatalf("concurrent create success=%d conflict=%d", createSuccesses, createConflicts)
	}

	created, err := repo.Create(ctx, catalogaudience.Individual, marker+" Alpha", true)
	if err != nil || !created.Active || created.ID <= 0 || created.DisplayOrder <= 0 || created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	if _, err = repo.Create(ctx, catalogaudience.Individual, marker+" alpha", true); !errors.Is(err, categories.ErrCategoryNameConflict) {
		t.Fatalf("duplicate=%v", err)
	}
	company, err := repo.Create(ctx, catalogaudience.Company, marker+" Alpha", true)
	if err != nil {
		t.Fatalf("same name in Company audience=%v", err)
	}
	individualList, err := repo.List(ctx, catalogaudience.Individual)
	if err != nil || categoryTestContainsID(individualList, company.ID) {
		t.Fatalf("Company category leaked into Individual list: %+v err=%v", individualList, err)
	}
	companyList, err := repo.List(ctx, catalogaudience.Company)
	if err != nil || !categoryTestContainsID(companyList, company.ID) || categoryTestContainsID(companyList, created.ID) {
		t.Fatalf("Company list isolation: %+v err=%v", companyList, err)
	}
	updated, err := repo.Update(ctx, catalogaudience.Individual, created.ID, marker+" Beta", false, created.UpdatedAt)
	if err != nil || updated.Active || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("update=%+v err=%v", updated, err)
	}
	if _, err = repo.Update(ctx, catalogaudience.Individual, created.ID, marker+" Stale", true, created.UpdatedAt); !errors.Is(err, categories.ErrStaleCategory) {
		t.Fatalf("stale=%v", err)
	}

	// Deux écrivains portant la même version sont sérialisés par FOR UPDATE.
	type outcome struct {
		value categories.Category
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
			value, writeErr := repo.Update(ctx, catalogaudience.Individual, created.ID, fmt.Sprintf("%s Race %d", marker, i), true, updated.UpdatedAt)
			results <- outcome{value, writeErr}
		}(i)
	}
	ready.Wait()
	close(start)
	successes, stale := 0, 0
	var winner categories.Category
	for range 2 {
		result := <-results
		if result.err == nil {
			successes++
			winner = result.value
		} else if errors.Is(result.err, categories.ErrStaleCategory) {
			stale++
		} else {
			t.Fatal(result.err)
		}
	}
	if successes != 1 || stale != 1 || !winner.UpdatedAt.After(updated.UpdatedAt) {
		t.Fatalf("success=%d stale=%d winner=%+v", successes, stale, winner)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, created.ID, updated.UpdatedAt); !errors.Is(err, categories.ErrStaleCategory) {
		t.Fatalf("stale delete=%v", err)
	}

	used, err := repo.Create(ctx, catalogaudience.Individual, marker+" Used", true)
	if err != nil {
		t.Fatal(err)
	}
	var usedSubcategoryID int64
	if err = pool.QueryRow(ctx, `INSERT INTO subcategories(customer_type,category_id,name) VALUES('INDIVIDUAL',$1,$2) RETURNING id`, used.ID, marker+" Used Child").Scan(&usedSubcategoryID); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, used.ID, used.UpdatedAt); !errors.Is(err, categories.ErrCategoryInUse) {
		t.Fatalf("in-use delete=%v", err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM subcategories WHERE id=$1`, usedSubcategoryID); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, used.ID, used.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, created.ID, winner.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, catalogaudience.Individual, created.ID, winner.UpdatedAt); !errors.Is(err, categories.ErrCategoryNotFound) {
		t.Fatalf("not found=%v", err)
	}

	deleteRace, err := repo.Create(ctx, catalogaudience.Individual, marker+" Delete Race", true)
	if err != nil {
		t.Fatal(err)
	}
	deleteStart := make(chan struct{})
	deleteResults := make(chan error, 2)
	go func() {
		<-deleteStart
		_, writeErr := repo.Update(ctx, catalogaudience.Individual, deleteRace.ID, marker+" Delete Race Updated", true, deleteRace.UpdatedAt)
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
		case errors.Is(raceErr, categories.ErrStaleCategory), errors.Is(raceErr, categories.ErrCategoryNotFound):
			expectedFailures++
		default:
			t.Fatal(raceErr)
		}
	}
	if wins != 1 || expectedFailures != 1 {
		t.Fatalf("delete/update wins=%d failures=%d", wins, expectedFailures)
	}
}

func TestCategoryRepositoryPreservesCreationOrderPostgreSQL(t *testing.T) {
	pool, marker := categoryPool(t)
	ctx := context.Background()
	repo := categories.NewRepository(pool)

	first, err := repo.Create(ctx, catalogaudience.Individual, marker+" B-Test", true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.Create(ctx, catalogaudience.Individual, marker+" A-Test", true)
	if err != nil {
		t.Fatal(err)
	}
	company, err := repo.Create(ctx, catalogaudience.Company, marker+" Company", true)
	if err != nil {
		t.Fatal(err)
	}
	if second.DisplayOrder != first.DisplayOrder+1 || company.DisplayOrder <= 0 {
		t.Fatalf("append/audience display orders=%d/%d/%d", first.DisplayOrder, second.DisplayOrder, company.DisplayOrder)
	}

	assertCategoryOrder(t, repo, catalogaudience.Individual, []int64{first.ID, second.ID})
	assertCategoryOrder(t, repo, catalogaudience.Company, []int64{company.ID})

	first, err = repo.Update(ctx, catalogaudience.Individual, first.ID, marker+" Z-Test", false, first.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	if first.DisplayOrder+1 != second.DisplayOrder {
		t.Fatalf("rename/toggle changed display order=%d/%d", first.DisplayOrder, second.DisplayOrder)
	}
	assertCategoryOrder(t, repo, catalogaudience.Individual, []int64{first.ID, second.ID})

	first, err = repo.Update(ctx, catalogaudience.Individual, first.ID, first.Name, true, first.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	assertCategoryOrder(t, repo, catalogaudience.Individual, []int64{first.ID, second.ID})

	if err = repo.Delete(ctx, catalogaudience.Individual, first.ID, first.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	assertCategoryOrder(t, repo, catalogaudience.Individual, []int64{second.ID})
}

func assertCategoryOrder(t *testing.T, repo *categories.Repository, audience catalogaudience.Audience, expected []int64) {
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

func categoryTestContainsID(values []categories.Category, id int64) bool {
	for _, value := range values {
		if value.ID == id {
			return true
		}
	}
	return false
}

func categoryPool(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement configuration impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "categories", "../../migrations")
	cfg.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	marker := fmt.Sprintf("B6CAT%d", time.Now().UnixNano())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, `DELETE FROM categories WHERE name LIKE $1`, marker+"%")
		pool.Close()
	})
	return pool, marker
}
