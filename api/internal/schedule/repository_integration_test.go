package schedule_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/schedule"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestRepositoryPostgreSQLAtomicSchedule(t *testing.T) {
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
	repository := schedule.NewRepository(pool)
	original, err := repository.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { restoreSchedule(t, pool, original) })

	if len(original.Days) != 7 || len(original.Days[0].Ranges) != 1 || original.Days[0].Ranges[0] != (schedule.Range{Start: "08:00", End: "17:00"}) || len(original.Days[5].Ranges) != 0 || len(original.Days[6].Ranges) != 0 {
		t.Fatalf("planning historique inattendu: %#v", original.Days)
	}
	target := targetWeek()
	updated, err := repository.Replace(ctx, original.Version, target)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Version.After(original.Version) || countRanges(updated.Days) != 19 || updated.Days[6].Ranges[1].End != "24:00" {
		t.Fatalf("round-trip cible incorrect: %#v", updated)
	}
	read, err := repository.Get(ctx)
	if err != nil || !read.Version.Equal(updated.Version) || countRanges(read.Days) != 19 || read.Days[6].Ranges[1].End != "24:00" {
		t.Fatalf("lecture autoritaire incorrecte: %#v %v", read, err)
	}
	if _, err = repository.Replace(ctx, original.Version, emptyWeek()); !errors.Is(err, schedule.ErrStaleSchedule) {
		t.Fatalf("version périmée acceptée: %v", err)
	}

	winnerA := emptyWeek()
	winnerA[0].Ranges = []schedule.Range{{Start: "01:00", End: "02:00"}}
	winnerB := emptyWeek()
	winnerB[1].Ranges = []schedule.Range{{Start: "03:00", End: "04:00"}}
	type outcome struct {
		value schedule.Schedule
		err   error
	}
	outcomes := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	for _, days := range [][]schedule.Day{winnerA, winnerB} {
		days := days
		go func() {
			ready.Done()
			<-start
			value, replaceErr := repository.Replace(ctx, updated.Version, days)
			outcomes <- outcome{value, replaceErr}
		}()
	}
	ready.Wait()
	close(start)
	successes, stales := 0, 0
	var winner schedule.Schedule
	for range 2 {
		result := <-outcomes
		if result.err == nil {
			successes++
			winner = result.value
		} else if errors.Is(result.err, schedule.ErrStaleSchedule) {
			stales++
		} else {
			t.Fatal(result.err)
		}
	}
	final, err := repository.Get(ctx)
	if err != nil || successes != 1 || stales != 1 || !final.Version.Equal(winner.Version) || !reflect.DeepEqual(final.Days, winner.Days) {
		t.Fatalf("concurrence incorrecte succès=%d stale=%d final=%#v err=%v", successes, stales, final, err)
	}
	var timezone, cutoff string
	if err = pool.QueryRow(ctx, `SELECT timezone,company_order_cutoff::text FROM store_settings`).Scan(&timezone, &cutoff); err != nil || timezone != "Europe/Zurich" || cutoff != "10:00:00" {
		t.Fatalf("paramètres altérés: %q %q %v", timezone, cutoff, err)
	}
}

func emptyWeek() []schedule.Day {
	days := make([]schedule.Day, 7)
	for index := range days {
		days[index] = schedule.Day{DayOfWeek: int16(index + 1), Ranges: []schedule.Range{}}
	}
	return days
}

func targetWeek() []schedule.Day {
	days := emptyWeek()
	for index := 0; index < 5; index++ {
		days[index].Ranges = []schedule.Range{{Start: "00:00", End: "11:30"}, {Start: "12:30", End: "16:00"}, {Start: "18:30", End: "24:00"}}
	}
	days[5].Ranges = []schedule.Range{{Start: "00:00", End: "11:30"}, {Start: "12:30", End: "24:00"}}
	days[6].Ranges = []schedule.Range{{Start: "00:00", End: "15:00"}, {Start: "17:30", End: "24:00"}}
	return days
}

func countRanges(days []schedule.Day) int {
	total := 0
	for _, day := range days {
		total += len(day.Ranges)
	}
	return total
}

func restoreSchedule(t *testing.T, pool *pgxpool.Pool, original schedule.Schedule) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `DELETE FROM store_hours`); err != nil {
		t.Fatal(err)
	}
	for _, day := range original.Days {
		for _, value := range day.Ranges {
			if _, err = tx.Exec(ctx, `INSERT INTO store_hours(day_of_week,open_time,close_time) VALUES($1,$2::time,$3::time)`, day.DayOfWeek, value.Start, value.End); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE store_settings SET updated_at=$1 WHERE TRUE`, original.Version); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
