package orders

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"

	"github.com/joho/godotenv"
)

func TestDeliveryConfigurationPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base de test interdite: %q", cfg.DBName)
	}
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	t.Cleanup(pool.Close)

	location := mustDeliveryLocation(t, "Europe/Zurich")
	monday := nextDeliveryWeekday(time.Date(2200, 1, 1, 9, 0, 0, 0, location), time.Monday)
	rollbackFixture := errors.New("rollback delivery fixture")
	err = NewTransactor(pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		configuration, err := store.LoadDeliveryConfiguration(ctx, monday)
		if err != nil {
			return err
		}
		cutoff, err := parseLocalTime("10:00:00")
		if err != nil {
			return err
		}
		if configuration.Timezone != "Europe/Zurich" || configuration.CompanyOrderCutoff != cutoff ||
			!configuration.ActiveWeekdays[1] || !configuration.ActiveWeekdays[3] {
			t.Fatalf("configuration PostgreSQL inattendue: %+v", configuration)
		}

		for _, test := range []struct {
			hour, minute, second int
			wantOffset           int
		}{
			{9, 59, 59, 1},
			{10, 0, 0, 3},
			{10, 0, 1, 3},
		} {
			logicalNow := time.Date(monday.Year(), monday.Month(), monday.Day(), test.hour, test.minute, test.second, 0, location)
			got, err := CalculateCompanyDeliveryDate(logicalNow, configuration)
			if err != nil || !sameDeliveryDate(got, monday.AddDate(0, 0, test.wantOffset)) {
				t.Fatalf("limite cut-off %s: date=%s err=%v", logicalNow, got, err)
			}
		}

		closedTuesday := monday.AddDate(0, 0, 1)
		openWednesday := monday.AddDate(0, 0, 2)
		if _, err := store.db.Exec(ctx, `INSERT INTO delivery_date_exceptions (exception_date, available, reason)
VALUES ($1, FALSE, '49B5-B4-B2 closed fixture'),
       ($2, TRUE, '49B5-B4-B2 open fixture');`, closedTuesday.Format("2006-01-02"), openWednesday.Format("2006-01-02")); err != nil {
			return err
		}
		configuration, err = store.LoadDeliveryConfiguration(ctx, monday)
		if err != nil {
			return err
		}
		got, err := CalculateCompanyDeliveryDate(monday, configuration)
		if err != nil || !sameDeliveryDate(got, openWednesday) {
			t.Fatalf("exception PostgreSQL: date=%s err=%v", got, err)
		}

		if _, err := store.db.Exec(ctx, `INSERT INTO store_exceptions (exception_date, closed, reason)
VALUES ($1, TRUE, '49B5-B4-B2 ignored legacy fixture');`, monday.AddDate(0, 0, 3).Format("2006-01-02")); err != nil {
			return err
		}
		configuration, err = store.LoadDeliveryConfiguration(ctx, monday.AddDate(0, 0, 2))
		if err != nil {
			return err
		}
		got, err = CalculateCompanyDeliveryDate(monday.AddDate(0, 0, 2), configuration)
		if err != nil || !sameDeliveryDate(got, monday.AddDate(0, 0, 3)) {
			t.Fatalf("legacy store_exceptions a influencé le calcul: date=%s err=%v", got, err)
		}
		return rollbackFixture
	})
	if !errors.Is(err, rollbackFixture) {
		t.Fatalf("rollback transactionnel non confirmé: %v", err)
	}
	var retained int
	if err := pool.QueryRow(ctx, `SELECT
    (SELECT COUNT(*) FROM delivery_date_exceptions WHERE reason LIKE '49B5-B4-B2%') +
    (SELECT COUNT(*) FROM store_exceptions WHERE reason LIKE '49B5-B4-B2%');`).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("fixture d'exception conservée: count=%d err=%v", retained, err)
	}
}

func nextDeliveryWeekday(value time.Time, weekday time.Weekday) time.Time {
	for value.Weekday() != weekday {
		value = value.AddDate(0, 0, 1)
	}
	return value
}

func sameDeliveryDate(left, right time.Time) bool {
	return left.Year() == right.Year() && left.Month() == right.Month() && left.Day() == right.Day()
}
