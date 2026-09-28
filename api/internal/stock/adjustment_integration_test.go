package stock

import (
	"context"
	"errors"
	"math"
	"os"
	"sync"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// Les ajustements concurrents partagent la même expected_quantity ; un seul écrit le Stock et son
// mouvement, et tout failpoint doit annuler les deux effets.
func TestAdjustmentPostgreSQLAtomicityAndConcurrency(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("PostgreSQL disabled")
	}
	_ = godotenv.Load("../../.env")
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "stock", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	defer pool.Close()
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM stock_movements WHERE product_reference LIKE 'E2E47G9E1-%'`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM products WHERE reference LIKE 'E2E47G9E1-%'`)
	}
	cleanup()
	defer cleanup()
	var adminID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,first_name,last_name,role,customer_type,active) VALUES('stock-adjustment-admin@example.invalid','fixture-not-a-password','Admin','Fixture','ADMIN','INDIVIDUAL',TRUE) RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal("create admin fixture")
	}
	if _, err := pool.Exec(ctx, `WITH category AS (INSERT INTO categories(name) VALUES('Stock fixture') RETURNING id),
subcategory AS (INSERT INTO subcategories(category_id,name) SELECT id,'Stock fixture' FROM category RETURNING id)
INSERT INTO tax_categories(name,rate) VALUES('Stock fixture',8.10)`); err != nil {
		t.Fatal("create product lookup fixtures")
	}
	createProduct := func(reference string, active bool, withStock bool) int64 {
		var id int64
		err := pool.QueryRow(ctx, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
SELECT $1,$1,c.id,sc.id,100,'KG',tc.id,5.000,$2
FROM categories c JOIN subcategories sc ON sc.category_id=c.id CROSS JOIN tax_categories tc
ORDER BY c.id,sc.id,tc.id LIMIT 1 RETURNING id`, reference, active).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		if withStock {
			if _, err := pool.Exec(ctx, `INSERT INTO stocks(product_id,quantity) VALUES($1,10.000)`, id); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	repository := NewRepository(pool)
	service := NewService(repository)

	existing := createProduct("E2E47G9E1-EXISTING", true, true)
	expected := "10.000"
	result, err := service.AdjustStock(ctx, adminID, existing, "2.500", &expected, MovementLoss)
	if err != nil || result.Quantity == nil || *result.Quantity != "2.500" || result.Critical != true {
		t.Fatalf("adjust result=%+v err=%v", result, err)
	}
	assertMovement(t, ctx, pool, existing, adminID, MovementLoss, "7.500", "10.000", "2.500", 1)
	if _, err := service.AdjustStock(ctx, adminID, existing, "2.5", result.Quantity, MovementAdjustment); !errors.Is(err, ErrInvalidDirection) {
		t.Fatalf("same quantity err=%v", err)
	}
	assertMovement(t, ctx, pool, existing, adminID, MovementLoss, "7.500", "10.000", "2.500", 1)

	missing := createProduct("E2E47G9E1-MISSING", true, false)
	created, err := service.AdjustStock(ctx, adminID, missing, "8", nil, MovementReceipt)
	if err != nil || created.Quantity == nil || *created.Quantity != "8.000" || created.Critical {
		t.Fatalf("missing result=%+v err=%v", created, err)
	}
	assertMovement(t, ctx, pool, missing, adminID, MovementReceipt, "8.000", "0.000", "8.000", 1)
	toZero := createProduct("E2E47G9E1-ZERO", true, true)
	zero, err := service.AdjustStock(ctx, adminID, toZero, "0", &expected, MovementLoss)
	if err != nil || zero.Quantity == nil || *zero.Quantity != "0.000" || !zero.Critical {
		t.Fatalf("zero result=%+v err=%v", zero, err)
	}
	assertMovement(t, ctx, pool, toZero, adminID, MovementLoss, "10.000", "10.000", "0.000", 1)

	directional := createProduct("E2E47G9E1-DIRECTION", true, true)
	for _, test := range []struct {
		quantity, movementType string
	}{
		{"9", MovementReceipt},
		{"11", MovementLoss},
		{"9", MovementReturn},
	} {
		if _, err := service.AdjustStock(ctx, adminID, directional, test.quantity, &expected, test.movementType); !errors.Is(err, ErrInvalidDirection) {
			t.Fatalf("quantity=%s type=%s err=%v", test.quantity, test.movementType, err)
		}
	}
	returned, err := service.AdjustStock(ctx, adminID, directional, "10.125", &expected, MovementReturn)
	if err != nil || returned.Quantity == nil || *returned.Quantity != "10.125" {
		t.Fatalf("return result=%+v err=%v", returned, err)
	}
	assertMovement(t, ctx, pool, directional, adminID, MovementReturn, "0.125", "10.000", "10.125", 1)

	rollback := createProduct("E2E47G9E1-ROLLBACK", true, true)
	if _, err := service.AdjustStock(ctx, math.MaxInt64, rollback, "11", &expected, MovementReceipt); err == nil {
		t.Fatal("movement insert failure expected")
	}
	var rollbackQuantity string
	var rollbackMovements int64
	if err := pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, rollback).Scan(&rollbackQuantity); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE product_id=$1`, rollback).Scan(&rollbackMovements); err != nil {
		t.Fatal(err)
	}
	if rollbackQuantity != "10.000" || rollbackMovements != 0 {
		t.Fatalf("rollback quantity=%s movements=%d", rollbackQuantity, rollbackMovements)
	}

	inactive := createProduct("E2E47G9E1-INACTIVE", false, true)
	if _, err := service.AdjustStock(ctx, adminID, inactive, "20", &expected, MovementReceipt); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("inactive err=%v", err)
	}

	concurrent := createProduct("E2E47G9E1-CONCURRENT", true, true)
	var wait sync.WaitGroup
	errorsFound := make(chan error, 2)
	for _, target := range []string{"15", "20"} {
		wait.Add(1)
		go func(value string) {
			defer wait.Done()
			_, err := service.AdjustStock(context.Background(), adminID, concurrent, value, &expected, MovementAdjustment)
			errorsFound <- err
		}(target)
	}
	wait.Wait()
	close(errorsFound)
	successes, conflicts := 0, 0
	for err := range errorsFound {
		if err == nil {
			successes++
		} else if errors.Is(err, ErrStockConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
	var current string
	if err := pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, concurrent).Scan(&current); err != nil {
		t.Fatal(err)
	}
	next := "30"
	if _, err := service.AdjustStock(ctx, adminID, concurrent, next, &current, MovementAdjustment); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := pool.QueryRow(ctx, `SELECT quantity_before::text FROM stock_movements WHERE product_id=$1 ORDER BY id DESC LIMIT 1`, concurrent).Scan(&before); err != nil || before != current {
		t.Fatalf("second before=%s current=%s err=%v", before, current, err)
	}
	down := "25.500"
	if _, err := service.AdjustStock(ctx, adminID, concurrent, down, &next, MovementAdjustment); err != nil {
		t.Fatal(err)
	}
}

func assertMovement(t *testing.T, ctx context.Context, pool *pgxpool.Pool, productID, adminID int64, movementType, quantity, before, after string, count int64) {
	t.Helper()
	var gotCount int64
	var gotType, gotQuantity, gotBefore, gotAfter string
	var gotActor int64
	var gotReason *string
	err := pool.QueryRow(ctx, `SELECT COUNT(*),MAX(movement_type::text),MAX(quantity)::text,MAX(quantity_before)::text,MAX(quantity_after)::text,MAX(created_by),MAX(reason) FROM stock_movements WHERE product_id=$1`, productID).Scan(&gotCount, &gotType, &gotQuantity, &gotBefore, &gotAfter, &gotActor, &gotReason)
	if err != nil || gotCount != count || gotType != movementType || gotQuantity != quantity || gotBefore != before || gotAfter != after || gotActor != adminID || gotReason != nil {
		t.Fatalf("movement count=%d type=%s quantity=%s before=%s after=%s actor=%d reason=%v err=%v", gotCount, gotType, gotQuantity, gotBefore, gotAfter, gotActor, gotReason, err)
	}
}
