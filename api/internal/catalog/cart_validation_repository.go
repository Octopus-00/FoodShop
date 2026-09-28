package catalog

import (
	"context"
	"fmt"
	"strings"

	"foodshop/api/internal/catalogaudience"
)

const cartProductsSelectSQL = `
SELECT
    p.id, p.reference, p.name, p.detail, publication.category_id, publication.subcategory_id,
    publication.price_cents, p.unit::text, p.unit_quantity::text,
    p.unit_content_value::text, p.unit_content_unit::text,
    p.weight_kg::text, p.origin, tc.rate::text,
    COALESCE(st.quantity >= requested.quantity, FALSE),
    p.image_path IS NOT NULL,
    promotion.id, promotion.promotional_price_cents, promotion.minimum_quantity, promotion.starts_at, promotion.ends_at,
    promotion.active, promotion.created_at, promotion.updated_at
FROM requested
JOIN products AS p ON p.id = requested.product_id
JOIN catalog_product_publications AS publication
  ON publication.product_id = p.id
 AND publication.customer_type = $1
 AND publication.active = TRUE
JOIN categories AS category
  ON category.id = publication.category_id
 AND category.customer_type = publication.customer_type
 AND category.active = TRUE
JOIN subcategories AS subcategory
  ON subcategory.id = publication.subcategory_id
 AND subcategory.category_id = publication.category_id
 AND subcategory.customer_type = publication.customer_type
 AND subcategory.active = TRUE
JOIN tax_categories AS tc ON tc.id = p.tax_category_id
LEFT JOIN stocks AS st ON st.product_id = p.id
LEFT JOIN catalog_product_promotions AS promotion ON promotion.publication_id = publication.id
ORDER BY requested.ordinal;`

// FindCartProducts effectue une seule lecture batch. La quantité n'est jamais
// interprétée comme un prix : PostgreSQL l'utilise uniquement pour comparer le
// stock NUMERIC exact disponible à la demande courante.
func (r *Repository) FindCartProducts(
	ctx context.Context,
	audience catalogaudience.Audience,
	items []CartValidationItem,
) ([]Product, error) {
	values := make([]string, len(items))
	arguments := make([]any, 1, 1+len(items)*2)
	arguments[0] = audience
	for index, item := range items {
		productArgument := index*2 + 2
		quantityArgument := productArgument + 1
		values[index] = fmt.Sprintf("($%d::bigint,$%d::numeric,%d)", productArgument, quantityArgument, index)
		arguments = append(arguments, item.ProductID, item.Quantity.PostgreSQLString())
	}
	// Seule la forme de la liste VALUES est assemblée par le code à partir
	// d'indices numériques. Les IDs et quantités restent dans arguments et sont
	// transmis via des placeholders $n, sans concaténation de valeurs utilisateur.
	query := "WITH requested(product_id,quantity,ordinal) AS (VALUES " + strings.Join(values, ",") + ") " + cartProductsSelectSQL
	rows, err := r.db.Query(ctx, query, arguments...)
	if err != nil {
		return nil, repositoryError("find cart products", err)
	}
	defer rows.Close()

	products := make([]Product, 0, len(items))
	for rows.Next() {
		product, scanErr := scanProduct(rows)
		if scanErr != nil {
			return nil, repositoryError("scan cart product", scanErr)
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, repositoryError("iterate cart products", err)
	}
	return products, nil
}
