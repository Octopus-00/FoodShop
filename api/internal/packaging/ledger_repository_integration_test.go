package packaging

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/joho/godotenv"
)

func TestLedgerPostgreSQLLifecycleConcurrencyAndCleanup(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL integration tests disabled")
	}
	_ = godotenv.Load("../../.env")
	ctx := context.Background()
	temporaryDB := testdb.Create(t, "packaging", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(ctx, testConfig)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	t.Cleanup(pool.Close)
	stamp := time.Now().UnixNano()
	var mainID, adminID, companyID int64
	mainEmail := fmt.Sprintf("packaging-ledger-main-%d@example.invalid", stamp)
	adminEmail := fmt.Sprintf("packaging-ledger-admin-%d@example.invalid", stamp)
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Rollback(ctx)
	if err := setup.QueryRow(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,'fixture-not-a-password','Ledger','Main','COMPANY','USER',TRUE) RETURNING id`, mainEmail).Scan(&mainID); err != nil {
		t.Fatal(err)
	}
	if err := setup.QueryRow(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,customer_type,role,active)
VALUES ($1,'fixture-not-a-password','Ledger','Admin','INDIVIDUAL','ADMIN',FALSE) RETURNING id`, adminEmail).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := setup.QueryRow(ctx, `INSERT INTO companies(company_name,address,postal_code,locality,country,active,main_account_user_id)
VALUES ($1,'Fixture street','1000','Lausanne','CH',TRUE,$2) RETURNING id`, fmt.Sprintf("Packaging ledger %d", stamp), mainID).Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	// Le compte doit être actif lors de son affectation comme compte principal,
	// puis devient inactif avant COMMIT afin de ne pas perturber les agrégats
	// globaux des autres packages exécutés en parallèle.
	if _, err := setup.Exec(ctx, `UPDATE users SET active=FALSE WHERE id=$1`, mainID); err != nil {
		t.Fatal(err)
	}
	if err := setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	typeIDs := make([]int64, 3)
	var maxSort int32
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order),0) FROM packaging_types`).Scan(&maxSort); err != nil {
		t.Fatal(err)
	}
	for index := range typeIDs {
		if err := pool.QueryRow(ctx, `INSERT INTO packaging_types(name,unit_value_cents,active,sort_order)
VALUES ($1,$2,FALSE,$3) RETURNING id`, fmt.Sprintf("Ledger fixture %d-%d", stamp, index), 100+index, maxSort+int32(index)+1).Scan(&typeIDs[index]); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanup, `DELETE FROM packaging_movements WHERE company_id=$1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM packaging_types WHERE id=ANY($1::bigint[])`, typeIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id=$1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM users WHERE id=ANY($1::bigint[])`, []int64{mainID, adminID})
	})

	repository := NewRepository(pool)
	service := NewService(repository)
	balances, err := service.Balance(ctx, companyID)
	if err != nil || len(balances) == 0 {
		t.Fatalf("initial balance=%+v err=%v", balances, err)
	}
	for _, item := range balances {
		if !item.Active || item.Balance != "0" {
			t.Fatalf("initial active zero balance=%+v", item)
		}
	}

	base := time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO packaging_movements
(company_id,packaging_type_id,movement_type,quantity_delta,created_by_user_id,occurred_at)
VALUES ($1,$2,'DELIVERY',14,$3,$4)`, companyID, typeIDs[0], adminID, base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	opening := int64(20)
	if _, err := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: typeIDs[0], MovementType: MovementOpeningBalance, QuantityDelta: &opening, OccurredAt: base, Reason: "Solde initial"}); err != nil {
		t.Fatal(err)
	}
	returned := int64(17)
	returnedResult, err := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: typeIDs[0], MovementType: MovementReturn, Quantity: &returned, OccurredAt: base.Add(2 * time.Hour), Reason: " Retour manuel "})
	if err != nil || returnedResult.Movement.OrderID != nil || returnedResult.Movement.QuantityDelta != "-17" || returnedResult.Movement.CreatedByUserID != adminID || returnedResult.Movement.Reason == nil || *returnedResult.Movement.Reason != "Retour manuel" {
		t.Fatalf("manual return=%+v err=%v", returnedResult, err)
	}
	adjustment := int64(-2)
	adjustmentResult, err := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: typeIDs[0], MovementType: MovementAdjustment, QuantityDelta: &adjustment, OccurredAt: base.Add(3 * time.Hour), Reason: "Inventaire"})
	if err != nil || adjustmentResult.Balance != "15" {
		t.Fatalf("adjustment=%+v err=%v", adjustmentResult, err)
	}
	balances, err = service.Balance(ctx, companyID)
	if err != nil {
		t.Fatal(err)
	}
	foundHistorical := false
	for _, item := range balances {
		if item.PackagingTypeID == typeIDs[0] {
			foundHistorical = !item.Active && item.Balance == "15"
		}
	}
	if !foundHistorical {
		t.Fatalf("inactive historical type missing: %+v", balances)
	}
	history, err := service.History(ctx, companyID)
	if err != nil || len(history) != 4 {
		t.Fatalf("history=%+v err=%v", history, err)
	}
	for index := 1; index < len(history); index++ {
		if history[index-1].OccurredAt.Before(history[index].OccurredAt) {
			t.Fatalf("history order=%+v", history)
		}
	}

	negativeReturn := int64(5)
	negative, err := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: typeIDs[1], MovementType: MovementReturn, Quantity: &negativeReturn, OccurredAt: base, Reason: "Ancien emballage"})
	if err != nil || negative.Balance != "-5" {
		t.Fatalf("negative balance=%+v err=%v", negative, err)
	}
	history, err = service.History(ctx, companyID)
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index < len(history); index++ {
		if history[index-1].OccurredAt.Equal(history[index].OccurredAt) && history[index-1].ID <= history[index].ID {
			t.Fatalf("history tie order=%+v", history)
		}
	}

	if _, err := pool.Exec(ctx, `UPDATE companies SET active=FALSE WHERE id=$1`, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Balance(ctx, companyID); err != nil {
		t.Fatalf("inactive Company balance: %v", err)
	}
	if _, err := service.History(ctx, companyID); err != nil {
		t.Fatalf("inactive Company history: %v", err)
	}
	if _, err := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: typeIDs[1], MovementType: MovementReturn, Quantity: &negativeReturn, OccurredAt: base, Reason: "Refus"}); !errors.Is(err, ErrCompanyInactive) {
		t.Fatalf("inactive Company mutation=%v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE companies SET active=TRUE WHERE id=$1`, companyID); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errorsChannel := make(chan error, 2)
	values := []int64{10, -3}
	var wait sync.WaitGroup
	for _, value := range values {
		value := value
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, createErr := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: typeIDs[2], MovementType: MovementOpeningBalance, QuantityDelta: &value, OccurredAt: base, Reason: "Concurrent initial"})
			errorsChannel <- createErr
		}()
	}
	close(start)
	wait.Wait()
	close(errorsChannel)
	success, duplicate := 0, 0
	for createErr := range errorsChannel {
		if createErr == nil {
			success++
		} else if errors.Is(createErr, ErrOpeningBalanceSet) {
			duplicate++
		} else {
			t.Fatal(createErr)
		}
	}
	if success != 1 || duplicate != 1 {
		t.Fatalf("opening concurrency success/duplicate=%d/%d", success, duplicate)
	}
	if _, err := service.Create(ctx, adminID, companyID, CreateMovementInput{PackagingTypeID: 9223372036854775807, MovementType: MovementReturn, Quantity: &negativeReturn, OccurredAt: base, Reason: "Absent"}); !errors.Is(err, ErrPackagingTypeAbsent) {
		t.Fatalf("missing type=%v", err)
	}
}
