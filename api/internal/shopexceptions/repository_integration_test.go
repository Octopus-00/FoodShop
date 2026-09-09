package shopexceptions_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/shopexceptions"
	"github.com/joho/godotenv"
)

func TestRepositoryPostgreSQLAggregateLifecycleConcurrencyAndInvariance(t *testing.T) {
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
	if _, err = lock.Exec(ctx, `SELECT pg_advisory_lock(495059)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = lock.Exec(context.Background(), `SELECT pg_advisory_unlock(495059)`); lock.Release() })
	_, _ = pool.Exec(ctx, `DELETE FROM company_shop_date_exceptions WHERE reason LIKE '49B5-B5-B1%'`)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM company_shop_date_exceptions WHERE reason LIKE '49B5-B5-B1%'`)
	})

	var settingsVersion time.Time
	var timezone, cutoff string
	var hours, deliveryDays, deliveryExceptions, orders, invoices, events, movements int64
	if err = pool.QueryRow(ctx, `SELECT updated_at,timezone,company_order_cutoff::text FROM store_settings`).Scan(&settingsVersion, &timezone, &cutoff); err != nil {
		t.Fatal(err)
	}
	for query, destination := range map[string]*int64{
		`SELECT COUNT(*) FROM store_hours`:              &hours,
		`SELECT COUNT(*) FROM delivery_days`:            &deliveryDays,
		`SELECT COUNT(*) FROM delivery_date_exceptions`: &deliveryExceptions,
		`SELECT COUNT(*) FROM orders`:                   &orders,
		`SELECT COUNT(*) FROM invoices`:                 &invoices,
		`SELECT COUNT(*) FROM order_events`:             &events,
		`SELECT COUNT(*) FROM stock_movements`:          &movements,
	} {
		if err = pool.QueryRow(ctx, query).Scan(destination); err != nil {
			t.Fatal(err)
		}
	}

	repository := shopexceptions.NewRepository(pool)
	reason := "49B5-B5-B1 fixture"
	date := time.Date(2092, 12, 24, 0, 0, 0, 0, time.UTC)
	type outcome struct {
		item shopexceptions.Exception
		err  error
	}
	results := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			ready.Done()
			<-start
			item, cause := repository.Create(ctx, date, &reason, []shopexceptions.Range{{Start: "18:30", End: "24:00"}})
			results <- outcome{item, cause}
		}()
	}
	ready.Wait()
	close(start)
	var created shopexceptions.Exception
	success, conflict := 0, 0
	for range 2 {
		result := <-results
		switch {
		case result.err == nil:
			success++
			created = result.item
		case errors.Is(result.err, shopexceptions.ErrDateExists):
			conflict++
		default:
			t.Fatal(result.err)
		}
	}
	if success != 1 || conflict != 1 || len(created.Ranges) != 1 || created.Ranges[0].End != "24:00" {
		t.Fatalf("success=%d conflict=%d created=%#v", success, conflict, created)
	}
	invalidDate := date.AddDate(0, 0, 2)
	if _, err = repository.Create(ctx, invalidDate, &reason, []shopexceptions.Range{{Start: "08:00", End: "12:00"}, {Start: "11:00", End: "13:00"}}); !errors.Is(err, shopexceptions.ErrInvalidInput) {
		t.Fatalf("invalid atomic create=%v", err)
	}
	var invalidParents int
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM company_shop_date_exceptions WHERE exception_date=$1`, invalidDate).Scan(&invalidParents); err != nil || invalidParents != 0 {
		t.Fatalf("invalid parent persisted=%d err=%v", invalidParents, err)
	}

	closed, err := repository.Update(ctx, created.ID, date, &reason, []shopexceptions.Range{}, created.UpdatedAt)
	if err != nil || len(closed.Ranges) != 0 || !closed.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("closed=%#v err=%v", closed, err)
	}
	opened, err := repository.Update(ctx, created.ID, date, &reason, []shopexceptions.Range{{Start: "08:00", End: "11:30"}, {Start: "18:30", End: "24:00"}}, closed.UpdatedAt)
	if err != nil || len(opened.Ranges) != 2 || !opened.UpdatedAt.After(closed.UpdatedAt) {
		t.Fatalf("opened=%#v err=%v", opened, err)
	}
	if _, err = repository.Update(ctx, created.ID, date, &reason, nil, closed.UpdatedAt); !errors.Is(err, shopexceptions.ErrStale) {
		t.Fatalf("stale=%v", err)
	}
	if _, err = repository.Update(ctx, created.ID, date, &reason, []shopexceptions.Range{{Start: "08:00", End: "12:00"}, {Start: "11:00", End: "13:00"}}, opened.UpdatedAt); !errors.Is(err, shopexceptions.ErrInvalidInput) {
		t.Fatalf("invalid atomic update=%v", err)
	}
	afterInvalid, err := repository.List(ctx)
	unchanged := findException(afterInvalid, created.ID)
	if err != nil || unchanged == nil || len(unchanged.Ranges) != 2 || !unchanged.UpdatedAt.Equal(opened.UpdatedAt) {
		t.Fatalf("aggregate changed after failed update=%#v err=%v", afterInvalid, err)
	}

	other, err := repository.Create(ctx, date.AddDate(0, 0, 1), &reason, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Update(ctx, created.ID, other.ExceptionDate, &reason, nil, opened.UpdatedAt); !errors.Is(err, shopexceptions.ErrDateExists) {
		t.Fatalf("date conflict=%v", err)
	}
	items, err := repository.List(ctx)
	fixtures := fixtureExceptions(items, reason)
	if err != nil || len(fixtures) != 2 || fixtures[0].ID != created.ID || fixtures[1].ID != other.ID {
		t.Fatalf("items=%#v err=%v", items, err)
	}

	updateResults := make(chan error, 2)
	ready = sync.WaitGroup{}
	ready.Add(2)
	start = make(chan struct{})
	for _, ranges := range [][]shopexceptions.Range{{{Start: "07:00", End: "09:00"}}, {{Start: "10:00", End: "12:00"}}} {
		ranges := ranges
		go func() {
			ready.Done()
			<-start
			_, cause := repository.Update(ctx, created.ID, date, &reason, ranges, opened.UpdatedAt)
			updateResults <- cause
		}()
	}
	ready.Wait()
	close(start)
	updateSuccess, updateStale := 0, 0
	for range 2 {
		cause := <-updateResults
		if cause == nil {
			updateSuccess++
		} else if errors.Is(cause, shopexceptions.ErrStale) {
			updateStale++
		} else {
			t.Fatal(cause)
		}
	}
	if updateSuccess != 1 || updateStale != 1 {
		t.Fatalf("update success=%d stale=%d", updateSuccess, updateStale)
	}

	items, err = repository.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	latestPointer := findException(items, created.ID)
	if latestPointer == nil {
		t.Fatal("updated fixture missing")
	}
	latest := *latestPointer
	mutationResults := make(chan error, 2)
	ready = sync.WaitGroup{}
	ready.Add(2)
	start = make(chan struct{})
	go func() { ready.Done(); <-start; mutationResults <- repository.Delete(ctx, latest.ID, latest.UpdatedAt) }()
	go func() {
		ready.Done()
		<-start
		_, cause := repository.Update(ctx, latest.ID, date, &reason, nil, latest.UpdatedAt)
		mutationResults <- cause
	}()
	ready.Wait()
	close(start)
	mutationSuccess, rejected := 0, 0
	for range 2 {
		cause := <-mutationResults
		if cause == nil {
			mutationSuccess++
		} else if errors.Is(cause, shopexceptions.ErrStale) || errors.Is(cause, shopexceptions.ErrNotFound) {
			rejected++
		} else {
			t.Fatal(cause)
		}
	}
	if mutationSuccess != 1 || rejected != 1 {
		t.Fatalf("mutation success=%d rejected=%d", mutationSuccess, rejected)
	}

	items, err = repository.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range fixtureExceptions(items, reason) {
		if err = repository.Delete(ctx, item.ID, item.UpdatedAt); err != nil {
			t.Fatal(err)
		}
	}
	var fixtureCount int64
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM company_shop_date_exceptions WHERE reason LIKE '49B5-B5-B1%'`).Scan(&fixtureCount); err != nil || fixtureCount != 0 {
		t.Fatalf("fixtures=%d err=%v", fixtureCount, err)
	}
	var afterVersion time.Time
	var afterTimezone, afterCutoff string
	if err = pool.QueryRow(ctx, `SELECT updated_at,timezone,company_order_cutoff::text FROM store_settings`).Scan(&afterVersion, &afterTimezone, &afterCutoff); err != nil {
		t.Fatal(err)
	}
	if !afterVersion.Equal(settingsVersion) || afterTimezone != timezone || afterCutoff != cutoff {
		t.Fatal("store_settings altered")
	}
	for query, before := range map[string]int64{`SELECT COUNT(*) FROM store_hours`: hours, `SELECT COUNT(*) FROM delivery_days`: deliveryDays, `SELECT COUNT(*) FROM delivery_date_exceptions`: deliveryExceptions, `SELECT COUNT(*) FROM orders`: orders, `SELECT COUNT(*) FROM invoices`: invoices, `SELECT COUNT(*) FROM order_events`: events, `SELECT COUNT(*) FROM stock_movements`: movements} {
		var after int64
		if err = pool.QueryRow(ctx, query).Scan(&after); err != nil || after != before {
			t.Fatalf("invariance query=%q before=%d after=%d err=%v", query, before, after, err)
		}
	}
}

func fixtureExceptions(items []shopexceptions.Exception, reason string) []shopexceptions.Exception {
	result := make([]shopexceptions.Exception, 0)
	for _, item := range items {
		if item.Reason != nil && *item.Reason == reason {
			result = append(result, item)
		}
	}
	return result
}

func findException(items []shopexceptions.Exception, id int64) *shopexceptions.Exception {
	for index := range items {
		if items[index].ID == id {
			return &items[index]
		}
	}
	return nil
}
