// Package filedeletion traite la file transactionnelle des fichiers à supprimer.
package filedeletion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Task contient uniquement ce dont le worker a besoin après la réservation.
type Task struct {
	ID           int64
	StorageKey   string
	AttemptCount int
}

type DB interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type Repository struct{ db DB }

func NewRepository(db DB) *Repository { return &Repository{db: db} }

const reserveNextSQL = `SELECT id, storage_key, attempt_count
FROM file_deletion_outbox
WHERE processed_at IS NULL
  AND next_attempt_at <= NOW()
ORDER BY id
FOR UPDATE SKIP LOCKED
LIMIT 1;`

const applyLeaseSQL = `UPDATE file_deletion_outbox
SET next_attempt_at = NOW() + make_interval(secs => $2)
WHERE id = $1
  AND processed_at IS NULL;`

// ReserveNext verrouille brièvement la première tâche éligible. SKIP LOCKED
// permet à plusieurs workers de prendre des tâches différentes sans attendre.
// next_attempt_at devient ensuite un lease : après un crash, la tâche redevient
// éligible automatiquement. Le fichier sera supprimé après le COMMIT, afin de ne
// jamais conserver un verrou PostgreSQL pendant un accès potentiellement lent.
func (r *Repository) ReserveNext(ctx context.Context, leaseDuration time.Duration) (*Task, error) {
	if leaseDuration <= 0 {
		return nil, errors.New("file deletion: invalid lease duration")
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, repositoryError("reserve begin", err)
	}
	defer tx.Rollback(ctx)

	var task Task
	err = tx.QueryRow(ctx, reserveNextSQL).Scan(&task.ID, &task.StorageKey, &task.AttemptCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, repositoryError("reserve select", err)
	}
	if _, err = tx.Exec(ctx, applyLeaseSQL, task.ID, leaseDuration.Seconds()); err != nil {
		return nil, repositoryError("reserve lease", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, repositoryError("reserve commit", err)
	}
	return &task, nil
}

const markProcessedSQL = `UPDATE file_deletion_outbox
SET processed_at = NOW(),
    last_error = NULL
WHERE id = $1
  AND processed_at IS NULL;`

// MarkProcessed termine une tâche encore pending. Zéro ligne est acceptable si
// un autre traitement l'a déjà terminée ; storage_key reste toujours inchangée.
func (r *Repository) MarkProcessed(ctx context.Context, id int64) error {
	if _, err := r.db.Exec(ctx, markProcessedSQL, id); err != nil {
		return repositoryError("mark processed", err)
	}
	return nil
}

const markFailedSQL = `UPDATE file_deletion_outbox
SET attempt_count = attempt_count + 1,
    next_attempt_at = $2,
    last_error = $3
WHERE id = $1
  AND processed_at IS NULL;`

// MarkFailed incrémente le compteur dans PostgreSQL au lieu d'écrire une valeur
// absolue. La tâche reste pending et aucun nombre maximal de retries ne l'abandonne.
func (r *Repository) MarkFailed(ctx context.Context, id int64, nextAttemptAt time.Time, safeError string) error {
	if _, err := r.db.Exec(ctx, markFailedSQL, id, nextAttemptAt, safeError); err != nil {
		return repositoryError("mark failed", err)
	}
	return nil
}

type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

func repositoryError(operation string, cause error) error {
	return fmt.Errorf("file deletion: %s: %w", operation, databaseCause{cause: cause})
}
