package orders

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/joho/godotenv"
)

// B2 fait de delivery_date_exceptions l'unique autorité fonctionnelle des
// exceptions de livraison utilisées pour les nouvelles commandes Company.
func TestDeliveryDateExceptionsOverrideCheckoutConfigurationPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "orders", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	monday := nextDeliveryWeekday(time.Date(2092, 1, 1, 9, 0, 0, 0, location), time.Monday)
	rollback := errors.New("rollback B2 delivery exception precedence")
	err = NewTransactor(pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		if _, insertErr := store.db.Exec(ctx, `INSERT INTO delivery_date_exceptions(exception_date,available,reason)
VALUES($1,FALSE,'49B5-B4-B1 closed fixture'),($2,TRUE,'49B5-B4-B1 open fixture')`,
			monday.AddDate(0, 0, 1), monday.AddDate(0, 0, 2)); insertErr != nil {
			return insertErr
		}
		configuration, loadErr := store.LoadDeliveryConfiguration(ctx, monday)
		if loadErr != nil {
			return loadErr
		}
		if len(configuration.DeliveryDateExceptions) != 2 {
			t.Fatalf("delivery_date_exceptions absentes du Checkout: %#v", configuration.DeliveryDateExceptions)
		}
		planned, calculateErr := CalculateCompanyDeliveryDate(monday, configuration)
		if calculateErr != nil || !sameDeliveryDate(planned, monday.AddDate(0, 0, 2)) {
			t.Fatalf("planned=%s err=%v", planned, calculateErr)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("rollback non confirmé: %v", err)
	}
	var retained int64
	if err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM delivery_date_exceptions WHERE reason LIKE '49B5-B4-B1%'`).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("fixtures retained=%d err=%v", retained, err)
	}
}
