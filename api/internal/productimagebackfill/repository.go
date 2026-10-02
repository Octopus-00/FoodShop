package productimagebackfill

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type Queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type PostgresRepository struct{ database Queryer }

func NewPostgresRepository(database Queryer) *PostgresRepository {
	return &PostgresRepository{database: database}
}

// ListProductImages est volontairement une lecture minimale et ordonnée. Cet
// adapter n'expose aucune primitive d'écriture PostgreSQL.
func (r *PostgresRepository) ListProductImages(ctx context.Context) ([]Product, error) {
	const query = `SELECT id, reference, image_path
FROM products
WHERE image_path IS NOT NULL
ORDER BY id ASC;`
	rows, err := r.database.Query(ctx, query)
	if err != nil {
		return nil, errors.New("list product images")
	}
	defer rows.Close()
	products := make([]Product, 0)
	for rows.Next() {
		var product Product
		if err := rows.Scan(&product.ID, &product.Reference, &product.ImagePath); err != nil {
			return nil, errors.New("scan product image")
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("iterate product images")
	}
	return products, nil
}
