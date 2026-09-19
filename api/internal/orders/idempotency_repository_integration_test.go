package orders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestFindByIdempotencyKeyPostgreSQL(t *testing.T) {
	pool, ownerA, ownerB, orderA, orderB, hashA, hashB := newIdempotencyIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(pool)

	find := func(owner int64, key string, hash [32]byte) IdempotencyResult {
		var result IdempotencyResult
		if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			result, err = store.FindByIdempotencyKey(ctx, owner, key, hash)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return result
	}

	matchA, ok := find(ownerA, "shared-key", hashA).(IdempotencyMatch)
	if !ok || matchA.Order.ID != orderA {
		t.Fatalf("match propriétaire A incorrect: %+v", matchA)
	}
	mismatch, ok := find(ownerA, "shared-key", hashB).(IdempotencyMismatch)
	if !ok || mismatch.ExistingOrderID != orderA {
		t.Fatalf("mismatch incorrect: %+v", mismatch)
	}
	matchB, ok := find(ownerB, "shared-key", hashB).(IdempotencyMatch)
	if !ok || matchB.Order.ID != orderB {
		t.Fatalf("espace propriétaire B incorrect: %+v", matchB)
	}
	if _, ok := find(ownerA, "absent-key", hashA).(IdempotencyAbsent); !ok {
		t.Fatal("clé absente non reconnue")
	}
}

func TestOrderIdempotencyConstraintsPostgreSQL(t *testing.T) {
	pool, ownerA, _, _, _, hashA, _ := newIdempotencyIntegrationFixture(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, idempotencyFixtureInsertSQL,
		"INVALID", ownerA, "constraint-key", hashA[:])
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "chk_orders_order_number_format" {
		t.Fatalf("format Order Number non protégé: %v", err)
	}
	// L'erreur précédente a invalidé la transaction ; le test de la clé est fait
	// dans une seconde transaction indépendante.
	_ = tx.Rollback(ctx)

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, idempotencyFixtureInsertSQL,
		fmt.Sprintf("FS-20260906-%06X", (ownerA+1000)%0x1000000), ownerA, " key", hashA[:])
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "chk_orders_idempotency_key_format" {
		t.Fatalf("format Idempotency-Key non protégé: %v", err)
	}
}

const idempotencyFixtureInsertSQL = `INSERT INTO orders
    (order_number,customer_user_id,created_by_user_id,payment_mode,planned_delivery_date,
     delivery_address,delivery_postal_code,delivery_locality,delivery_country,
     idempotency_key,idempotency_request_hash,
     total_ht_exact_cents,total_ht_cents,total_vat_cents,cash_rounding_cents,total_ttc_cents,total_ttc_rounding_policy,customer_type)
VALUES ($1,$2,$2,'DELIVERY','2026-09-07','Rue test 1','1000','Lausanne','CH',
        $3,$4,0.000,0,0,0,0,'CASH_0_05','INDIVIDUAL')
RETURNING id;`

func newIdempotencyIntegrationFixture(t *testing.T) (
	*pgxpool.Pool,
	int64,
	int64,
	int64,
	int64,
	[32]byte,
	[32]byte,
) {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "orders", "../../migrations")
	cfg.DBName = temporaryDB.Name
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	stamp := time.Now().UnixNano()
	insertUser := func(label string) int64 {
		var id int64
		err := pool.QueryRow(ctx, `INSERT INTO users
            (customer_number,email,password_hash,first_name,last_name,customer_type,role,active)
            VALUES ($1,$2,'fixture-not-a-password','Test','Idempotence','INDIVIDUAL','USER',TRUE)
            RETURNING id`,
			fmt.Sprintf("47D7-%d-%s", stamp, label),
			fmt.Sprintf("47d7-%d-%s@example.invalid", stamp, label),
		).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ownerA, ownerB := insertUser("a"), insertUser("b")
	var hashA, hashB [32]byte
	hashA[0], hashB[0] = 0xA1, 0xB2
	insertOrder := func(owner int64, hash [32]byte) int64 {
		var id int64
		number := fmt.Sprintf("FS-20260906-%06X", owner%0x1000000)
		if err := pool.QueryRow(ctx, idempotencyFixtureInsertSQL, number, owner, "shared-key", hash[:]).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	orderA, orderB := insertOrder(ownerA, hashA), insertOrder(ownerB, hashB)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM orders WHERE id=ANY($1)`, []int64{orderA, orderB})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM users WHERE id=ANY($1)`, []int64{ownerA, ownerB})
		pool.Close()
	})
	return pool, ownerA, ownerB, orderA, orderB, hashA, hashB
}
