package filedeletion_test

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/filedeletion"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

const temporaryOutboxSQL = `CREATE TEMP TABLE file_deletion_outbox (
    id BIGSERIAL PRIMARY KEY,
    storage_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT
);`

// La base PostgreSQL réelle est nécessaire pour prouver les leases et SKIP LOCKED : deux workers
// concurrents doivent réserver des tâches distinctes et rendre les tâches expirées de nouveau
// disponibles.
func TestRepositoryIntegration(t *testing.T) {
	pool := outboxPool(t)
	ctx := context.Background()
	connection, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal("acquisition connexion impossible")
	}
	t.Cleanup(connection.Release)
	if _, err := connection.Exec(ctx, temporaryOutboxSQL); err != nil {
		t.Fatal("table Outbox temporaire impossible")
	}
	repository := filedeletion.NewRepository(connection)

	if task, err := repository.ReserveNext(ctx, 5*time.Minute); err != nil || task != nil {
		t.Fatal("queue vide incorrecte")
	}
	first := insertOutbox(t, ctx, connection, "first.jpg", "NOW()", false)
	second := insertOutbox(t, ctx, connection, "second.jpg", "NOW()", false)
	insertOutbox(t, ctx, connection, "future.jpg", "NOW() + INTERVAL '1 hour'", false)
	insertOutbox(t, ctx, connection, "processed.jpg", "NOW()", true)

	task, err := repository.ReserveNext(ctx, 5*time.Minute)
	if err != nil || task == nil || task.ID != first || task.AttemptCount != 0 || task.StorageKey != "first.jpg" {
		t.Fatal("première réservation incorrecte")
	}
	var leasedUntil time.Time
	if err := connection.QueryRow(ctx, "SELECT next_attempt_at FROM file_deletion_outbox WHERE id=$1", first).Scan(&leasedUntil); err != nil || time.Until(leasedUntil) < 4*time.Minute {
		t.Fatal("lease non appliqué")
	}
	task, err = repository.ReserveNext(ctx, 5*time.Minute)
	if err != nil || task == nil || task.ID != second {
		t.Fatal("ordre déterministe incorrect")
	}
	if task, err = repository.ReserveNext(ctx, 5*time.Minute); err != nil || task != nil {
		t.Fatal("tâche future, traitée ou sous lease sélectionnée")
	}

	if _, err := connection.Exec(ctx, "UPDATE file_deletion_outbox SET next_attempt_at=NOW()-INTERVAL '1 second' WHERE id=$1", first); err != nil {
		t.Fatal(err)
	}
	task, err = repository.ReserveNext(ctx, 5*time.Minute)
	if err != nil || task == nil || task.ID != first {
		t.Fatal("tâche non reprise après expiration du lease")
	}
	next := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	if err := repository.MarkFailed(ctx, first, next, "file removal failed"); err != nil {
		t.Fatal(err)
	}
	var attempts int
	var actualNext time.Time
	var lastError *string
	var processedAt *time.Time
	if err := connection.QueryRow(ctx, `SELECT attempt_count,next_attempt_at,last_error,processed_at
		FROM file_deletion_outbox WHERE id=$1`, first).Scan(&attempts, &actualNext, &lastError, &processedAt); err != nil ||
		attempts != 1 || !actualNext.Equal(next) || lastError == nil || *lastError != "file removal failed" || processedAt != nil {
		t.Fatal("MarkFailed incorrect")
	}
	if task, err = repository.ReserveNext(ctx, 5*time.Minute); err != nil || task != nil {
		t.Fatal("retry futur repris immédiatement")
	}
	if _, err := connection.Exec(ctx, "UPDATE file_deletion_outbox SET next_attempt_at=NOW()-INTERVAL '1 second' WHERE id=$1", first); err != nil {
		t.Fatal(err)
	}
	if task, err = repository.ReserveNext(ctx, 5*time.Minute); err != nil || task == nil || task.AttemptCount != 1 {
		t.Fatal("retry éligible non repris")
	}
	if err := repository.MarkProcessed(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, "SELECT processed_at,last_error FROM file_deletion_outbox WHERE id=$1", first).Scan(&processedAt, &lastError); err != nil || processedAt == nil || lastError != nil {
		t.Fatal("MarkProcessed incorrect")
	}

	absentID := insertOutbox(t, ctx, connection, "products/42/absent.png", "NOW()", false)
	worker := filedeletion.NewWorker(repository, mustImageStore(t), nil)
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatal("fichier absent non traité")
	}
	if err := connection.QueryRow(ctx, "SELECT processed_at FROM file_deletion_outbox WHERE id=$1", absentID).Scan(&processedAt); err != nil || processedAt == nil {
		t.Fatal("tâche du fichier absent non terminée")
	}
}

func TestConcurrentReservationsUseDifferentTasks(t *testing.T) {
	pool := outboxPool(t)
	ctx := context.Background()
	lock, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_lock(450009)"); err != nil {
		t.Fatal(err)
	}
	defer lock.Exec(context.Background(), "SELECT pg_advisory_unlock(450009)")
	const firstID, secondID int64 = -4500002, -4500001
	if _, err := pool.Exec(ctx, "DELETE FROM file_deletion_outbox WHERE id IN ($1,$2)", firstID, secondID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM file_deletion_outbox WHERE id IN ($1,$2)", firstID, secondID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO file_deletion_outbox (id,storage_key) VALUES
		($1,'test-45q/concurrent-a.jpg'),($2,'test-45q/concurrent-b.jpg')`, firstID, secondID); err != nil {
		t.Fatal("fixtures concurrentes impossibles")
	}

	start := make(chan struct{})
	ids := make(chan int64, 2)
	errs := make(chan error, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			task, err := filedeletion.NewRepository(pool).ReserveNext(ctx, 5*time.Minute)
			if err != nil {
				errs <- err
				return
			}
			if task == nil {
				errs <- context.Canceled
				return
			}
			ids <- task.ID
		}()
	}
	close(start)
	group.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	first, second := <-ids, <-ids
	if first == second || (first != firstID && first != secondID) || (second != firstID && second != secondID) {
		t.Fatal("réservations concurrentes incorrectes")
	}
}

func outboxPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	temporaryDB := testdb.Create(t, "filedeletion", "../../migrations")
	cfg.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), cfg)
	if err != nil {
		t.Fatal("connexion à foodshop impossible")
	}
	t.Cleanup(pool.Close)
	return pool
}

func insertOutbox(t *testing.T, ctx context.Context, connection *pgxpool.Conn, name, nextExpression string, processed bool) int64 {
	t.Helper()
	query := `INSERT INTO file_deletion_outbox (storage_key,next_attempt_at,processed_at)
		VALUES ($1, ` + nextExpression + `, CASE WHEN $2 THEN NOW() ELSE NULL END) RETURNING id`
	var id int64
	if err := connection.QueryRow(ctx, query, name, processed).Scan(&id); err != nil {
		t.Fatal("fixture Outbox impossible")
	}
	return id
}

func mustImageStore(t *testing.T) *storage.LocalImageStore {
	t.Helper()
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}
