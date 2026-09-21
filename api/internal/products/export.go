package products

import (
	"context"
	"errors"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

// ExportProduct porte uniquement les données stables et réimportables du
// Product physique. Les données de catalogue propres à chaque audience restent
// dans Publications ; stock, promotions et images sont volontairement absents.
type ExportProduct struct {
	ID                int64
	Reference         string
	ExpectedUpdatedAt time.Time
	Name              string
	Detail            *string
	Unit              string
	UnitQuantity      *string
	UnitContentValue  *string
	UnitContentUnit   *string
	WeightKg          *string
	Origin            *string
	TaxCategoryID     int64
	MinimumStock      string
	Publications      []ExportPublication
}

type ExportPublication struct {
	Audience      catalogaudience.Audience
	CategoryID    int64
	SubcategoryID int64
	PriceCents    int32
	Active        bool
}

type productExportRepository interface {
	ExportProducts(context.Context) ([]ExportProduct, error)
}

// ExportAdminProducts ne normalise pas les valeurs relues : l'export doit
// rester capable de transporter les unités historiques G/L/ML sans leur
// appliquer les règles des nouvelles mutations.
func (s *Service) ExportAdminProducts(ctx context.Context) ([]ExportProduct, error) {
	repository, ok := s.repository.(productExportRepository)
	if !ok {
		return nil, serviceError("export products dependencies", errors.New("product export repository unavailable"))
	}
	products, err := repository.ExportProducts(ctx)
	if err != nil {
		return nil, serviceError("export products", err)
	}
	return products, nil
}

const exportProductsSQL = `SELECT
    p.id,p.reference,p.updated_at,p.name,p.detail,p.unit::text,
    trim_scale(p.unit_quantity)::text,trim_scale(p.unit_content_value)::text,
    p.unit_content_unit::text,trim_scale(p.weight_kg)::text,p.origin,
    p.tax_category_id,trim_scale(p.minimum_stock)::text
FROM products p
ORDER BY p.id ASC`

const exportPublicationsSQL = `SELECT
    publication.product_id,publication.customer_type::text,
    publication.category_id,publication.subcategory_id,
    publication.price_cents,publication.active
FROM catalog_product_publications publication
ORDER BY publication.product_id ASC,
    CASE publication.customer_type
        WHEN 'INDIVIDUAL' THEN 0
        WHEN 'COMPANY' THEN 1
        ELSE 2
    END ASC`

// ExportProducts lit l'ensemble du document dans un unique snapshot
// REPEATABLE READ READ ONLY. Deux requêtes ordonnées évitent le N+1 tout en
// permettant de représenter explicitement un Product sans publication.
func (r *Repository) ExportProducts(ctx context.Context) ([]ExportProduct, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, repositoryError("export begin", err)
	}
	defer tx.Rollback(ctx)

	products, positions, err := readExportProducts(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err = readExportPublications(ctx, tx, products, positions); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, repositoryError("export commit", err)
	}
	return products, nil
}

func readExportProducts(ctx context.Context, tx pgx.Tx) ([]ExportProduct, map[int64]int, error) {
	rows, err := tx.Query(ctx, exportProductsSQL)
	if err != nil {
		return nil, nil, repositoryError("export products", err)
	}
	defer rows.Close()
	products := []ExportProduct{}
	positions := make(map[int64]int)
	for rows.Next() {
		var product ExportProduct
		if err = rows.Scan(&product.ID, &product.Reference, &product.ExpectedUpdatedAt,
			&product.Name, &product.Detail, &product.Unit, &product.UnitQuantity,
			&product.UnitContentValue, &product.UnitContentUnit, &product.WeightKg,
			&product.Origin, &product.TaxCategoryID, &product.MinimumStock); err != nil {
			return nil, nil, repositoryError("export product scan", err)
		}
		product.Publications = []ExportPublication{}
		positions[product.ID] = len(products)
		products = append(products, product)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, repositoryError("export product rows", err)
	}
	return products, positions, nil
}

func readExportPublications(ctx context.Context, tx pgx.Tx, products []ExportProduct, positions map[int64]int) error {
	rows, err := tx.Query(ctx, exportPublicationsSQL)
	if err != nil {
		return repositoryError("export publications", err)
	}
	defer rows.Close()
	seen := make(map[int64]map[catalogaudience.Audience]struct{})
	for rows.Next() {
		var productID int64
		var publication ExportPublication
		if err = rows.Scan(&productID, &publication.Audience, &publication.CategoryID,
			&publication.SubcategoryID, &publication.PriceCents, &publication.Active); err != nil {
			return repositoryError("export publication scan", err)
		}
		position, exists := positions[productID]
		if !exists || !catalogaudience.Valid(publication.Audience) {
			return repositoryError("export publication consistency", errors.New("publication has no valid product or audience"))
		}
		if seen[productID] == nil {
			seen[productID] = make(map[catalogaudience.Audience]struct{})
		}
		if _, duplicate := seen[productID][publication.Audience]; duplicate {
			return repositoryError("export publication consistency", errors.New("duplicate product audience"))
		}
		seen[productID][publication.Audience] = struct{}{}
		products[position].Publications = append(products[position].Publications, publication)
	}
	if err = rows.Err(); err != nil {
		return repositoryError("export publication rows", err)
	}
	return nil
}
