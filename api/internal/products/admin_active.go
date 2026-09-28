package products

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrProductStateConflict = errors.New("product already has requested active state")

type AdminActiveResult struct {
	ID        int64
	Active    bool
	UpdatedAt time.Time
}

type adminActiveRepository interface {
	SetAdminActive(context.Context, int64, bool, time.Time) (AdminActiveResult, error)
}

func (s *Service) SetAdminProductActive(ctx context.Context, id int64, active bool, expectedUpdatedAt time.Time) (AdminActiveResult, error) {
	if id <= 0 || expectedUpdatedAt.IsZero() {
		return AdminActiveResult{}, invalid("request", "id and expected_updated_at must be valid")
	}
	repository, ok := s.repository.(adminActiveRepository)
	if !ok {
		return AdminActiveResult{}, serviceError("admin active dependencies", errors.New("admin active repository unavailable"))
	}
	result, err := repository.SetAdminActive(ctx, id, active, expectedUpdatedAt)
	if err != nil {
		return AdminActiveResult{}, mapServiceError("admin active", err)
	}
	return result, nil
}

func (r *Repository) SetAdminActive(ctx context.Context, id int64, active bool, expectedUpdatedAt time.Time) (AdminActiveResult, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminActiveResult{}, repositoryError("admin active begin", err)
	}
	defer tx.Rollback(ctx)
	// Le verrou et la comparaison de version rendent atomiques le contrôle
	// expected_updated_at, le refus d'un état déjà atteint et la publication du
	// nouvel état actif.
	var current bool
	var currentUpdatedAt time.Time
	if err = tx.QueryRow(ctx, `SELECT active,updated_at FROM products WHERE id=$1 FOR UPDATE`, id).Scan(&current, &currentUpdatedAt); errors.Is(err, pgx.ErrNoRows) {
		return AdminActiveResult{}, ErrProductNotFound
	} else if err != nil {
		return AdminActiveResult{}, repositoryError("admin active lock", err)
	}
	if !currentUpdatedAt.Equal(expectedUpdatedAt) {
		return AdminActiveResult{}, ErrProductVersionConflict
	}
	if current == active {
		return AdminActiveResult{}, ErrProductStateConflict
	}
	var result AdminActiveResult
	if err = tx.QueryRow(ctx, `UPDATE products SET active=$2,updated_at=NOW() WHERE id=$1 RETURNING id,active,updated_at`, id, active).Scan(&result.ID, &result.Active, &result.UpdatedAt); err != nil {
		return AdminActiveResult{}, repositoryError("admin active update", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminActiveResult{}, repositoryError("admin active commit", err)
	}
	return result, nil
}
