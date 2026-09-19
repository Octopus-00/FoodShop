package orders

import (
	"context"
	"errors"
	"os"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
)

type transactionDouble struct {
	open               bool
	commitErr          error
	rollbackErr        error
	commitCalls        int
	rollbackCalls      int
	effectiveRollbacks int
	commitContext      context.Context
	rollbackContext    context.Context
}

func (*transactionDouble) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	panic("unexpected Exec")
}

func (*transactionDouble) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("unexpected Query")
}

func (*transactionDouble) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("unexpected QueryRow")
}

func (tx *transactionDouble) Commit(ctx context.Context) error {
	tx.commitCalls++
	tx.commitContext = ctx
	if tx.commitErr != nil {
		return tx.commitErr
	}
	tx.open = false
	return nil
}

func (tx *transactionDouble) Rollback(ctx context.Context) error {
	tx.rollbackCalls++
	tx.rollbackContext = ctx
	if tx.open {
		tx.effectiveRollbacks++
		tx.open = false
	}
	return tx.rollbackErr
}

func TestWithinTransactionSuccess(t *testing.T) {
	ctx := context.WithValue(context.Background(), transactionContextKey{}, "success")
	tx := &transactionDouble{open: true}
	beginCalls := 0
	transactor := newTransactor(func(got context.Context) (transaction, error) {
		beginCalls++
		if got != ctx {
			t.Fatal("Begin n'a pas reçu le contexte appelant")
		}
		return tx, nil
	})
	callbackCalls := 0
	err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		callbackCalls++
		if store == nil || store.db != tx {
			t.Fatal("store non lié à la transaction ouverte")
		}
		return nil
	})
	if err != nil || beginCalls != 1 || callbackCalls != 1 || tx.commitCalls != 1 {
		t.Fatalf("succès incorrect: err=%v begin=%d callback=%d commit=%d", err, beginCalls, callbackCalls, tx.commitCalls)
	}
	if tx.rollbackCalls != 1 || tx.effectiveRollbacks != 0 {
		t.Fatalf("rollback après Commit: appels=%d effectifs=%d", tx.rollbackCalls, tx.effectiveRollbacks)
	}
	if tx.commitContext != ctx || tx.rollbackContext != ctx {
		t.Fatal("Commit/Rollback n'ont pas reçu le contexte appelant")
	}
}

func TestWithinTransactionCallbackErrorHasPriority(t *testing.T) {
	callbackErr := errors.New("business failure")
	rollbackErr := errors.New("secondary rollback failure")
	tx := &transactionDouble{open: true, rollbackErr: rollbackErr}
	transactor := newTransactor(func(context.Context) (transaction, error) { return tx, nil })

	err := transactor.WithinTransaction(context.Background(), func(*TransactionStore) error {
		return callbackErr
	})
	if !errors.Is(err, callbackErr) || errors.Is(err, rollbackErr) {
		t.Fatalf("priorité d'erreur incorrecte: %v", err)
	}
	if tx.commitCalls != 0 || tx.rollbackCalls != 1 || tx.effectiveRollbacks != 1 {
		t.Fatalf("fin de transaction incorrecte: commit=%d rollback=%d effectif=%d", tx.commitCalls, tx.rollbackCalls, tx.effectiveRollbacks)
	}
}

func TestWithinTransactionBeginErrorSkipsCallback(t *testing.T) {
	beginErr := errors.New("begin unavailable")
	transactor := newTransactor(func(context.Context) (transaction, error) { return nil, beginErr })
	called := false
	err := transactor.WithinTransaction(context.Background(), func(*TransactionStore) error {
		called = true
		return nil
	})
	if called || !errors.Is(err, beginErr) || err.Error() != "orders transaction: begin failed" {
		t.Fatalf("échec Begin incorrect: called=%v err=%v", called, err)
	}
}

func TestWithinTransactionCommitError(t *testing.T) {
	commitErr := errors.New("commit unavailable")
	tx := &transactionDouble{open: true, commitErr: commitErr}
	transactor := newTransactor(func(context.Context) (transaction, error) { return tx, nil })
	err := transactor.WithinTransaction(context.Background(), func(*TransactionStore) error { return nil })
	if !errors.Is(err, commitErr) || err.Error() != "orders transaction: commit failed" {
		t.Fatalf("échec Commit incorrect: %v", err)
	}
	if tx.commitCalls != 1 || tx.effectiveRollbacks != 1 {
		t.Fatalf("nettoyage après Commit échoué: commit=%d rollback=%d", tx.commitCalls, tx.effectiveRollbacks)
	}
}

func TestWithinTransactionPanicRollsBackAndPropagates(t *testing.T) {
	tx := &transactionDouble{open: true}
	transactor := newTransactor(func(context.Context) (transaction, error) { return tx, nil })
	const panicValue = "fixture panic"
	defer func() {
		if recovered := recover(); recovered != panicValue {
			t.Fatalf("panic récupéré=%v", recovered)
		}
		if tx.rollbackCalls != 1 || tx.effectiveRollbacks != 1 || tx.commitCalls != 0 {
			t.Fatalf("panic mal nettoyé: commit=%d rollback=%d", tx.commitCalls, tx.rollbackCalls)
		}
	}()
	_ = transactor.WithinTransaction(context.Background(), func(*TransactionStore) error {
		panic(panicValue)
	})
}

func TestWithinTransactionContextCancellation(t *testing.T) {
	t.Run("before begin", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		called := false
		transactor := newTransactor(func(got context.Context) (transaction, error) {
			if got != ctx {
				t.Fatal("contexte remplacé")
			}
			return nil, got.Err()
		})
		err := transactor.WithinTransaction(ctx, func(*TransactionStore) error { called = true; return nil })
		if called || !errors.Is(err, context.Canceled) {
			t.Fatalf("annulation avant Begin: called=%v err=%v", called, err)
		}
	})

	t.Run("during callback", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		tx := &transactionDouble{open: true}
		transactor := newTransactor(func(context.Context) (transaction, error) { return tx, nil })
		err := transactor.WithinTransaction(ctx, func(*TransactionStore) error {
			cancel()
			return ctx.Err()
		})
		if !errors.Is(err, context.Canceled) || tx.commitCalls != 0 || tx.effectiveRollbacks != 1 {
			t.Fatalf("annulation pendant callback incorrecte: err=%v commit=%d rollback=%d", err, tx.commitCalls, tx.effectiveRollbacks)
		}
	})

	t.Run("before commit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		tx := &transactionDouble{open: true}
		transactor := newTransactor(func(context.Context) (transaction, error) { return tx, nil })
		err := transactor.WithinTransaction(ctx, func(*TransactionStore) error {
			cancel()
			tx.commitErr = ctx.Err()
			return nil
		})
		if !errors.Is(err, context.Canceled) || tx.commitContext != ctx || tx.effectiveRollbacks != 1 {
			t.Fatalf("annulation avant Commit incorrecte: err=%v rollback=%d", err, tx.effectiveRollbacks)
		}
	})
}

type transactionContextKey struct{}

func TestPostgreSQLTransactorIntegration(t *testing.T) {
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
	t.Cleanup(pool.Close)
	connection, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(connection.Release)
	if _, err := connection.Exec(ctx, `CREATE TEMP TABLE orders_transaction_test (value INTEGER NOT NULL);`); err != nil {
		t.Fatal(err)
	}
	transactor := NewTransactor(connection)

	rollbackErr := errors.New("rollback fixture")
	err = transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		if _, err := store.db.Exec(ctx, `INSERT INTO orders_transaction_test (value) VALUES (1);`); err != nil {
			return err
		}
		return rollbackErr
	})
	if !errors.Is(err, rollbackErr) || transactionTestCount(t, ctx, connection) != 0 {
		t.Fatal("rollback PostgreSQL non atomique")
	}

	if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
		_, err := store.db.Exec(ctx, `INSERT INTO orders_transaction_test (value) VALUES (2);`)
		return err
	}); err != nil || transactionTestCount(t, ctx, connection) != 1 {
		t.Fatal("commit PostgreSQL non atomique")
	}
}

type transactionCountQueryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func transactionTestCount(t *testing.T, ctx context.Context, db transactionCountQueryRower) int {
	t.Helper()
	var count int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM orders_transaction_test;`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}
