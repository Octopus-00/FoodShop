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
	"foodshop/api/internal/testdb"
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
	temporaryDB := testdb.Create(t, "deliverydays", "../../migrations")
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
	originalHours, originalHoursSequence := readStoreHoursState(t, pool)
	originalSettings := readStoreSettingsState(t, pool)
	originalDayVersions := readDayVersions(t, pool)
	t.Cleanup(func() {
		restoreConfiguration(t, pool, original, originalHours, originalHoursSequence, originalDayVersions)
		restoredHours, restoredSequence := readStoreHoursState(t, pool)
		restoredSettings := readStoreSettingsState(t, pool)
		if !reflect.DeepEqual(restoredHours, originalHours) || restoredSequence != originalHoursSequence {
			t.Fatalf("store_hours non restauré exactement: avant=%#v/%#v après=%#v/%#v", originalHours, originalHoursSequence, restoredHours, restoredSequence)
		}
		if restoredSettings != originalSettings {
			t.Fatalf("store_settings non restauré exactement: avant=%#v après=%#v", originalSettings, restoredSettings)
		}
	})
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
	currentSettings := readStoreSettingsState(t, pool)
	if currentSettings.ID != originalSettings.ID || currentSettings.Timezone != originalSettings.Timezone ||
		currentSettings.Cutoff != originalSettings.Cutoff || !currentSettings.CreatedAt.Equal(originalSettings.CreatedAt) {
		t.Fatalf("paramètres hors version altérés: avant=%#v après=%#v", originalSettings, currentSettings)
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

func restoreConfiguration(
	t *testing.T,
	pool *pgxpool.Pool,
	original deliverydays.Configuration,
	originalHours []storeHourState,
	originalHoursSequence storeHourSequenceState,
	dayVersions map[int16]time.Time,
) {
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
	for _, value := range originalHours {
		if _, err = tx.Exec(
			ctx,
			`INSERT INTO store_hours(id,day_of_week,open_time,close_time,created_at,updated_at) VALUES($1,$2,$3::time,$4::time,$5,$6)`,
			value.ID, value.Day, value.Open, value.Close, value.CreatedAt, value.UpdatedAt,
		); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE store_settings SET updated_at=$1`, original.Version); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `SELECT setval('store_hours_id_seq',$1,$2)`, originalHoursSequence.LastValue, originalHoursSequence.IsCalled); err != nil {
		t.Fatal(err)
	}
}
