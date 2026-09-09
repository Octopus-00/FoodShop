package deliverydays_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/deliverydays"
	"foodshop/api/internal/schedule"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestRepositoryPostgreSQLAtomicSharedVersion(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("configuration de test absente")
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
	lockConnection, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lockConnection.Exec(ctx, `SELECT pg_advisory_lock(495003)`); err != nil {
		lockConnection.Release()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = lockConnection.Exec(context.Background(), `SELECT pg_advisory_unlock(495003)`)
		lockConnection.Release()
	})
	repository := deliverydays.NewRepository(pool)
	scheduleRepository := schedule.NewRepository(pool)
	original, err := repository.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	originalSchedule, err := scheduleRepository.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	originalDayVersions := readDayVersions(t, pool)
	t.Cleanup(func() { restoreConfiguration(t, pool, original, originalSchedule, originalDayVersions) })
	if !reflect.DeepEqual(original.Days, historicalDays()) {
		t.Fatalf("jours historiques inattendus: %#v", original.Days)
	}

	target := targetDays()
	updated, err := repository.Replace(ctx, original.Version, target)
	if err != nil || !updated.Version.After(original.Version) || !reflect.DeepEqual(updated.Days, target) {
		t.Fatalf("updated=%#v err=%v", updated, err)
	}
	if _, err = repository.Replace(ctx, original.Version, historicalDays()); !errors.Is(err, deliverydays.ErrStaleDeliveryDays) {
		t.Fatalf("version périmée acceptée: %v", err)
	}

	// Un PUT Schedule avance la version partagée et rend Delivery Days stale.
	afterSchedule, err := scheduleRepository.Replace(ctx, updated.Version, originalSchedule.Days)
	if err != nil || !afterSchedule.Version.After(updated.Version) {
		t.Fatalf("Schedule partagé err=%v value=%#v", err, afterSchedule)
	}
	if _, err = repository.Replace(ctx, updated.Version, historicalDays()); !errors.Is(err, deliverydays.ErrStaleDeliveryDays) {
		t.Fatalf("Delivery Days non stale après Schedule: %v", err)
	}

	// Un PUT Delivery Days avance la même version et rend Schedule stale.
	afterDelivery, err := repository.Replace(ctx, afterSchedule.Version, target)
	if err != nil || !afterDelivery.Version.After(afterSchedule.Version) {
		t.Fatalf("Delivery partagé err=%v value=%#v", err, afterDelivery)
	}
	if _, err = scheduleRepository.Replace(ctx, afterSchedule.Version, originalSchedule.Days); !errors.Is(err, schedule.ErrStaleSchedule) {
		t.Fatalf("Schedule non stale après Delivery Days: %v", err)
	}

	// Deux remplacements concurrents ne peuvent pas fusionner leurs semaines.
	winnerA := historicalDays()
	winnerB := allActiveDays()
	type outcome struct {
		value deliverydays.Configuration
		err   error
	}
	outcomes := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	for _, days := range [][]deliverydays.Day{winnerA, winnerB} {
		days := days
		go func() {
			ready.Done()
			<-start
			value, replaceErr := repository.Replace(ctx, afterDelivery.Version, days)
			outcomes <- outcome{value: value, err: replaceErr}
		}()
	}
	ready.Wait()
	close(start)
	successes, stales := 0, 0
	var winner deliverydays.Configuration
	for range 2 {
		result := <-outcomes
		if result.err == nil {
			successes++
			winner = result.value
		} else if errors.Is(result.err, deliverydays.ErrStaleDeliveryDays) {
			stales++
		} else {
			t.Fatal(result.err)
		}
	}
	final, err := repository.Get(ctx)
	if err != nil || successes != 1 || stales != 1 || !final.Version.Equal(winner.Version) || !reflect.DeepEqual(final.Days, winner.Days) {
		t.Fatalf("concurrence succès=%d stale=%d final=%#v winner=%#v err=%v", successes, stales, final, winner, err)
	}
	var timezone, cutoff string
	if err = pool.QueryRow(ctx, `SELECT timezone,company_order_cutoff::text FROM store_settings`).Scan(&timezone, &cutoff); err != nil || timezone != "Europe/Zurich" || cutoff != "10:00:00" {
		t.Fatalf("paramètres altérés: %q %q %v", timezone, cutoff, err)
	}
}

func historicalDays() []deliverydays.Day {
	days := make([]deliverydays.Day, 7)
	for index := range days {
		days[index] = deliverydays.Day{DayOfWeek: int16(index + 1), Active: index == 1 || index == 3}
	}
	return days
}

func targetDays() []deliverydays.Day {
	days := historicalDays()
	for index := range days {
		days[index].Active = index == 0 || index == 2 || index == 4
	}
	return days
}

func allActiveDays() []deliverydays.Day {
	days := historicalDays()
	for index := range days {
		days[index].Active = true
	}
	return days
}

func readDayVersions(t *testing.T, pool *pgxpool.Pool) map[int16]time.Time {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT day_of_week,updated_at FROM delivery_days`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := make(map[int16]time.Time, 7)
	for rows.Next() {
		var day int16
		var version time.Time
		if err = rows.Scan(&day, &version); err != nil {
			t.Fatal(err)
		}
		result[day] = version
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func restoreConfiguration(t *testing.T, pool *pgxpool.Pool, original deliverydays.Configuration, originalSchedule schedule.Schedule, dayVersions map[int16]time.Time) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, day := range original.Days {
		if _, err = tx.Exec(ctx, `UPDATE delivery_days SET active=$1,updated_at=$2 WHERE day_of_week=$3`, day.Active, dayVersions[day.DayOfWeek], day.DayOfWeek); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM store_hours`); err != nil {
		t.Fatal(err)
	}
	for _, day := range originalSchedule.Days {
		for _, value := range day.Ranges {
			if _, err = tx.Exec(ctx, `INSERT INTO store_hours(day_of_week,open_time,close_time) VALUES($1,$2::time,$3::time)`, day.DayOfWeek, value.Start, value.End); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE store_settings SET updated_at=$1`, original.Version); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
