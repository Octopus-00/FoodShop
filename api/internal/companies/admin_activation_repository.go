package companies

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *Repository) SetCompanyActive(ctx context.Context, id int64, expected time.Time, active bool) (result error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("companies: transactions unsupported")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("companies: begin active transition: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); result == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			result = fmt.Errorf("companies: rollback active transition: %w", rollbackErr)
		}
	}()

	// active appartient à la Company seule. Cette transition ne modifie ni le
	// Main Account, ni les Employees, ni leurs permissions : ces états restent
	// indépendants et sont tous revalidés par les opérations qui les exigent.
	var currentActive bool
	var currentUpdatedAt time.Time
	err = tx.QueryRow(ctx, `SELECT active,updated_at FROM companies WHERE id=$1 FOR UPDATE;`, id).
		Scan(&currentActive, &currentUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return fmt.Errorf("companies: lock active target: %w", err)
	}
	if !currentUpdatedAt.Equal(expected) {
		return ErrCompanyStale
	}
	if currentActive == active {
		if active {
			return ErrCompanyAlreadyActive
		}
		return ErrCompanyAlreadyInactive
	}

	command, err := tx.Exec(ctx, `UPDATE companies
SET active=$2,updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1 AND updated_at=$3 AND active<>$2;`, id, active, expected)
	if err != nil {
		return fmt.Errorf("companies: update active state: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ErrCompanyStale
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("companies: commit active transition: %w", err)
	}
	return nil
}
