package deliveryexceptions_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/deliveryexceptions"
	"github.com/joho/godotenv"
)

func TestRepositoryPostgreSQLLifecycleConcurrencyAndInvariance(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base interdite: %q", cfg.DBName)
	}
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	lock, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lock.Exec(ctx, `SELECT pg_advisory_lock(495041)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = lock.Exec(context.Background(), `SELECT pg_advisory_unlock(495041)`); lock.Release() })
	_, _ = pool.Exec(ctx, `DELETE FROM delivery_date_exceptions WHERE reason LIKE '49B5-B4-B1%'`)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM delivery_date_exceptions WHERE reason LIKE '49B5-B4-B1%'`)
	})
	var settingsVersion time.Time
	var timezone, cutoff string
	if err = pool.QueryRow(ctx, `SELECT updated_at,timezone,company_order_cutoff::text FROM store_settings`).Scan(&settingsVersion, &timezone, &cutoff); err != nil {
		t.Fatal(err)
	}
	repository := deliveryexceptions.NewRepository(pool)
	reason := "49B5-B4-B1 fixture"
	date := time.Date(2091, 12, 22, 0, 0, 0, 0, time.UTC)
	type outcome struct {
		item deliveryexceptions.Exception
		err  error
	}
	out := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			ready.Done()
			<-start
			item, cause := repository.Create(ctx, date, false, &reason)
			out <- outcome{item, cause}
		}()
	}
	ready.Wait()
	close(start)
	success, duplicates := 0, 0
	var item deliveryexceptions.Exception
	for range 2 {
		result := <-out
		if result.err == nil {
			success++
			item = result.item
		} else if errors.Is(result.err, deliveryexceptions.ErrDateExists) {
			duplicates++
		} else {
			t.Fatal(result.err)
		}
	}
	if success != 1 || duplicates != 1 {
		t.Fatalf("success=%d duplicates=%d", success, duplicates)
	}
	updated, err := repository.Update(ctx, item.ID, date, true, nil, item.UpdatedAt)
	if err != nil || !updated.UpdatedAt.After(item.UpdatedAt) {
		t.Fatalf("updated=%#v err=%v", updated, err)
	}
	if _, err = repository.Update(ctx, item.ID, date, false, &reason, item.UpdatedAt); !errors.Is(err, deliveryexceptions.ErrStale) {
		t.Fatalf("stale=%v", err)
	}
	otherDate := date.AddDate(0, 0, 1)
	other, err := repository.Create(ctx, otherDate, false, &reason)
	if err != nil {
		t.Fatal(err)
	}
	ordered, err := repository.List(ctx)
	if err != nil || len(ordered) != 2 || ordered[0].ID != item.ID || ordered[1].ID != other.ID {
		t.Fatalf("ordered=%#v err=%v", ordered, err)
	}
	if _, err = repository.Update(ctx, item.ID, otherDate, true, nil, updated.UpdatedAt); !errors.Is(err, deliveryexceptions.ErrDateExists) {
		t.Fatalf("duplicate update=%v", err)
	}
	if err = repository.Delete(ctx, other.ID, other.UpdatedAt); err != nil {
		t.Fatal(err)
	}

	// Deux mises à jour portant la même version ne peuvent pas toutes deux gagner.
	updateOutcomes := make(chan error, 2)
	ready = sync.WaitGroup{}
	ready.Add(2)
	start = make(chan struct{})
	for _, available := range []bool{false, true} {
		available := available
		go func() {
			ready.Done()
			<-start
			_, cause := repository.Update(ctx, item.ID, date, available, &reason, updated.UpdatedAt)
			updateOutcomes <- cause
		}()
	}
	ready.Wait()
	close(start)
	updateSuccess, updateStale := 0, 0
	for range 2 {
		cause := <-updateOutcomes
		if cause == nil {
			updateSuccess++
		} else if errors.Is(cause, deliveryexceptions.ErrStale) {
			updateStale++
		} else {
			t.Fatal(cause)
		}
	}
	if updateSuccess != 1 || updateStale != 1 {
		t.Fatalf("update success=%d stale=%d", updateSuccess, updateStale)
	}
	items, err := repository.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%#v err=%v", items, err)
	}
	latest := items[0]

	// DELETE et PUT avec la même version ont un seul gagnant et ne recréent jamais la ligne.
	type mutationOutcome struct {
		name string
		err  error
	}
	mutationOutcomes := make(chan mutationOutcome, 2)
	ready = sync.WaitGroup{}
	ready.Add(2)
	start = make(chan struct{})
	go func() {
		ready.Done()
		<-start
		mutationOutcomes <- mutationOutcome{name: "DELETE", err: repository.Delete(ctx, latest.ID, latest.UpdatedAt)}
	}()
	go func() {
		ready.Done()
		<-start
		_, cause := repository.Update(ctx, latest.ID, date, !latest.Available, &reason, latest.UpdatedAt)
		mutationOutcomes <- mutationOutcome{name: "PUT", err: cause}
	}()
	ready.Wait()
	close(start)
	mutationSuccess, mutationRejected := 0, 0
	for range 2 {
		outcome := <-mutationOutcomes
		t.Logf("DELETE/PUT concurrency: %s returned %v", outcome.name, outcome.err)
		if outcome.err == nil {
			mutationSuccess++
		} else if errors.Is(outcome.err, deliveryexceptions.ErrStale) || errors.Is(outcome.err, deliveryexceptions.ErrNotFound) {
			mutationRejected++
		} else {
			t.Fatal(outcome.err)
		}
	}
	if mutationSuccess != 1 || mutationRejected != 1 {
		t.Fatalf("delete/update success=%d rejected=%d", mutationSuccess, mutationRejected)
	}
	items, err = repository.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 1 {
		if err = repository.Delete(ctx, items[0].ID, items[0].UpdatedAt); err != nil {
			t.Fatal(err)
		}
	} else if len(items) != 0 {
		t.Fatalf("unexpected item count=%d", len(items))
	}
	if err = repository.Delete(ctx, latest.ID, latest.UpdatedAt); !errors.Is(err, deliveryexceptions.ErrNotFound) {
		t.Fatal(err)
	}
	var after time.Time
	var afterTimezone, afterCutoff string
	var legacy, fixtures int64
	if err = pool.QueryRow(ctx, `SELECT updated_at,timezone,company_order_cutoff::text FROM store_settings`).Scan(&after, &afterTimezone, &afterCutoff); err != nil {
		t.Fatal(err)
	}
	if !after.Equal(settingsVersion) || timezone != afterTimezone || cutoff != afterCutoff {
		t.Fatalf("settings altered")
	}
	if err = pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM store_exceptions),(SELECT COUNT(*) FROM delivery_date_exceptions WHERE reason LIKE '49B5-B4-B1%')`).Scan(&legacy, &fixtures); err != nil || legacy != 0 || fixtures != 0 {
		t.Fatalf("legacy=%d fixtures=%d err=%v", legacy, fixtures, err)
	}
}
