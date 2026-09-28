package schedule_test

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
	"foodshop/api/internal/schedule"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// Le test concurrent vérifie la version optimiste du planning singleton et l'atomicité du
// remplacement de toutes les plages, sans planning partiellement visible.
func TestRepositoryPostgreSQLAtomicSchedule(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("configuration de test absente")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "schedule", "../../migrations")
	cfg.DBName = temporaryDB.Name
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
	originalHours, originalSequence := readStoreHoursState(t, pool)
	originalSettings := readStoreSettingsState(t, pool)
	original, err := repository.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		restoreSchedule(t, pool, originalHours, originalSequence, original.Version)
		restoredHours, restoredSequence := readStoreHoursState(t, pool)
		restoredSettings := readStoreSettingsState(t, pool)
		if !reflect.DeepEqual(restoredHours, originalHours) || restoredSequence != originalSequence {
			t.Fatalf("store_hours non restauré exactement: avant=%#v/%#v après=%#v/%#v", originalHours, originalSequence, restoredHours, restoredSequence)
		}
		if restoredSettings != originalSettings {
			t.Fatalf("store_settings non restauré exactement: avant=%#v après=%#v", originalSettings, restoredSettings)
		}
	})

	if len(original.Days) != 7 {
		t.Fatalf("planning initial incomplet: %#v", original.Days)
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
	currentSettings := readStoreSettingsState(t, pool)
	if currentSettings.ID != originalSettings.ID || currentSettings.Timezone != originalSettings.Timezone ||
		currentSettings.Cutoff != originalSettings.Cutoff || !currentSettings.CreatedAt.Equal(originalSettings.CreatedAt) {
		t.Fatalf("paramètres hors version altérés: avant=%#v après=%#v", originalSettings, currentSettings)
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

type storeHourState struct {
	ID        int64
	Day       int16
	Open      string
	Close     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type storeHourSequenceState struct {
	LastValue int64
	IsCalled  bool
}

type storeSettingsState struct {
	ID        int64
	Timezone  string
	Cutoff    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func readStoreHoursState(t *testing.T, pool *pgxpool.Pool) ([]storeHourState, storeHourSequenceState) {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `SELECT id,day_of_week,open_time::text,close_time::text,created_at,updated_at FROM store_hours ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := make([]storeHourState, 0)
	for rows.Next() {
		var value storeHourState
		if err = rows.Scan(&value.ID, &value.Day, &value.Open, &value.Close, &value.CreatedAt, &value.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		result = append(result, value)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	var sequence storeHourSequenceState
	if err = pool.QueryRow(ctx, `SELECT last_value,is_called FROM store_hours_id_seq`).Scan(&sequence.LastValue, &sequence.IsCalled); err != nil {
		t.Fatal(err)
	}
	return result, sequence
}

func readStoreSettingsState(t *testing.T, pool *pgxpool.Pool) storeSettingsState {
	t.Helper()
	var result storeSettingsState
	err := pool.QueryRow(
		context.Background(),
		`SELECT id,timezone,company_order_cutoff::text,created_at,updated_at FROM store_settings`,
	).Scan(&result.ID, &result.Timezone, &result.Cutoff, &result.CreatedAt, &result.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func restoreSchedule(
	t *testing.T,
	pool *pgxpool.Pool,
	original []storeHourState,
	sequence storeHourSequenceState,
	settingsVersion time.Time,
) {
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
	for _, value := range original {
		if _, err = tx.Exec(
			ctx,
			`INSERT INTO store_hours(id,day_of_week,open_time,close_time,created_at,updated_at) VALUES($1,$2,$3::time,$4::time,$5,$6)`,
			value.ID, value.Day, value.Open, value.Close, value.CreatedAt, value.UpdatedAt,
		); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE store_settings SET updated_at=$1 WHERE TRUE`, settingsVersion); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `SELECT setval('store_hours_id_seq',$1,$2)`, sequence.LastValue, sequence.IsCalled); err != nil {
		t.Fatal(err)
	}
}
