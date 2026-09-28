package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Toutes les transitions d'état prennent ce verrou avant le verrou de ligne.
// Deux désactivations d'Admins sont ainsi sérialisées et ne peuvent pas laisser
// FoodShop sans Admin actif.
const adminActivationAdvisoryLock int64 = 49002003

type AdminActivationBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type PostgreSQLAdminActivationRepository struct{ db AdminActivationBeginner }

func NewPostgreSQLAdminActivationRepository(db AdminActivationBeginner) *PostgreSQLAdminActivationRepository {
	return &PostgreSQLAdminActivationRepository{db: db}
}

func (r *PostgreSQLAdminActivationRepository) SetAdminUserActive(ctx context.Context, targetID int64, expected time.Time, active bool) (result error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("users: begin active transition: %w", technicalError{cause: err})
	}
	defer func() {
		if rollbackErr := tx.Rollback(context.Background()); result == nil && rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			result = fmt.Errorf("users: rollback active transition: %w", technicalError{cause: rollbackErr})
		}
	}()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1);`, adminActivationAdvisoryLock); err != nil {
		return fmt.Errorf("users: lock active transitions: %w", technicalError{cause: err})
	}
	var role string
	var currentActive bool
	var currentUpdatedAt time.Time
	err = tx.QueryRow(ctx, `SELECT role::text,active,updated_at FROM users WHERE id=$1 FOR UPDATE;`, targetID).
		Scan(&role, &currentActive, &currentUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAdminUserNotFound
	}
	if err != nil {
		return fmt.Errorf("users: lock active target: %w", technicalError{cause: err})
	}
	if !currentUpdatedAt.Equal(expected) {
		return ErrAdminUserStale
	}
	if currentActive == active {
		if active {
			return ErrAdminUserAlreadyActive
		}
		return ErrAdminUserAlreadyInactive
	}
	if !active && role == RoleAdmin {
		// Désactiver un Admin est interdit si aucun autre Admin actif ne subsiste.
		// Le verrou advisory pris plus haut rend cette règle globale atomique entre
		// plusieurs transitions concurrentes.
		var anotherActiveAdmin bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE role='ADMIN' AND active=TRUE AND id<>$1);`, targetID).Scan(&anotherActiveAdmin); err != nil {
			return fmt.Errorf("users: check last active admin: %w", technicalError{cause: err})
		}
		if !anotherActiveAdmin {
			return ErrLastActiveAdmin
		}
	}
	var changedAt time.Time
	err = tx.QueryRow(ctx, `UPDATE users SET active=$2,updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=$1 AND updated_at=$3 AND active<>$2 RETURNING updated_at;`, targetID, active, expected).Scan(&changedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAdminUserStale
	}
	if err != nil {
		return fmt.Errorf("users: update active state: %w", technicalError{cause: err})
	}
	if !active {
		// La désactivation et la révocation des sessions existantes partagent la
		// transaction : aucun compte inactif ne conserve une session non révoquée.
		if _, err = tx.Exec(ctx, `UPDATE sessions SET revoked_at=$2 WHERE user_id=$1 AND revoked_at IS NULL;`, targetID, changedAt); err != nil {
			return fmt.Errorf("users: revoke sessions: %w", technicalError{cause: err})
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("users: commit active transition: %w", technicalError{cause: err})
	}
	return nil
}
