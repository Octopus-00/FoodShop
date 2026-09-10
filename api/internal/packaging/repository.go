package packaging

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Repository struct{ db querier }

func NewRepository(db querier) *Repository { return &Repository{db: db} }

// ListActive retourne uniquement les types proposés pour une nouvelle
// finalisation, dans l'ordre métier persistant et non dans l'ordre des IDs.
func (repository *Repository) ListActive(ctx context.Context) ([]Type, error) {
	rows, err := repository.db.Query(ctx, `SELECT id,name,unit_value_cents,active,sort_order
FROM packaging_types
WHERE active=TRUE
ORDER BY sort_order,id`)
	if err != nil {
		return nil, errors.New("list active packaging types")
	}
	defer rows.Close()
	types := make([]Type, 0)
	for rows.Next() {
		var item Type
		if err := rows.Scan(&item.ID, &item.Name, &item.UnitValueCents, &item.Active, &item.SortOrder); err != nil {
			return nil, errors.New("scan active packaging type")
		}
		types = append(types, item)
	}
	if rows.Err() != nil {
		return nil, errors.New("iterate active packaging types")
	}
	return types, nil
}
