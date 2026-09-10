package categories_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestCategoryRepositoryPostgreSQL(t *testing.T) {
	pool, marker := categoryPool(t)
	ctx := context.Background()
	repo := categories.NewRepository(pool)

	createResults := make(chan error, 2)
	createStart := make(chan struct{})
	for _, name := range []string{marker + " Concurrent", marker + " concurrent"} {
		go func(name string) {
			<-createStart
			_, createErr := repo.Create(ctx, name, true)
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

	created, err := repo.Create(ctx, marker+" Alpha", true)
	if err != nil || !created.Active || created.ID <= 0 || created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	if _, err = repo.Create(ctx, marker+" alpha", true); !errors.Is(err, categories.ErrCategoryNameConflict) {
		t.Fatalf("duplicate=%v", err)
	}
	updated, err := repo.Update(ctx, created.ID, marker+" Beta", false, created.UpdatedAt)
	if err != nil || updated.Active || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("update=%+v err=%v", updated, err)
	}
	if _, err = repo.Update(ctx, created.ID, marker+" Stale", true, created.UpdatedAt); !errors.Is(err, categories.ErrStaleCategory) {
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
			value, writeErr := repo.Update(ctx, created.ID, fmt.Sprintf("%s Race %d", marker, i), true, updated.UpdatedAt)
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
	if err = repo.Delete(ctx, created.ID, updated.UpdatedAt); !errors.Is(err, categories.ErrStaleCategory) {
		t.Fatalf("stale delete=%v", err)
	}

	var usedID int64
	var usedUpdated time.Time
	if err = pool.QueryRow(ctx, `SELECT c.id,c.updated_at FROM categories c JOIN subcategories s ON s.category_id=c.id LIMIT 1`).Scan(&usedID, &usedUpdated); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, usedID, usedUpdated); !errors.Is(err, categories.ErrCategoryInUse) {
		t.Fatalf("in-use delete=%v", err)
	}
	if err = repo.Delete(ctx, created.ID, winner.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if err = repo.Delete(ctx, created.ID, winner.UpdatedAt); !errors.Is(err, categories.ErrCategoryNotFound) {
		t.Fatalf("not found=%v", err)
	}

	deleteRace, err := repo.Create(ctx, marker+" Delete Race", true)
	if err != nil {
		t.Fatal(err)
	}
	deleteStart := make(chan struct{})
	deleteResults := make(chan error, 2)
	go func() {
		<-deleteStart
		_, writeErr := repo.Update(ctx, deleteRace.ID, marker+" Delete Race Updated", true, deleteRace.UpdatedAt)
		deleteResults <- writeErr
	}()
	go func() { <-deleteStart; deleteResults <- repo.Delete(ctx, deleteRace.ID, deleteRace.UpdatedAt) }()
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

func categoryPool(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement configuration impossible")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base interdite: %q", cfg.DBName)
	}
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
