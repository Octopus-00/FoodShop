package promotions

import (
	"context"
	"errors"
	"strings"
	"time"

	"foodshop/api/internal/catalogaudience"
	"github.com/jackc/pgx/v5"
)

// AdminAudienceCounterDB est la frontière SQL minimale du compteur partagé par
// la page Promotions et la synthèse opérationnelle Admin.
type AdminAudienceCounterDB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Le statut Admin est une projection de la configuration et de l'instant fourni ;
// EFFECTIVE, SCHEDULED ou EXPIRED ne sont jamais persistés dans la Promotion.
const audiencePromotionStatus = `CASE WHEN promotion.id IS NULL THEN 'NONE'
 WHEN NOT promotion.active THEN 'INACTIVE'
 WHEN promotion.ends_at IS NOT NULL AND $3 >= promotion.ends_at THEN 'EXPIRED'
 WHEN promotion.starts_at IS NOT NULL AND $3 < promotion.starts_at THEN 'SCHEDULED'
 ELSE 'EFFECTIVE' END`

const adminAudiencePromotionWhere = ` FROM catalog_product_publications publication
JOIN products product ON product.id=publication.product_id
JOIN categories category ON category.id=publication.category_id AND category.customer_type=publication.customer_type
JOIN subcategories subcategory ON subcategory.id=publication.subcategory_id AND subcategory.customer_type=publication.customer_type
LEFT JOIN catalog_product_promotions promotion ON promotion.publication_id=publication.id
WHERE publication.customer_type=$1
AND ($2='' OR product.reference ILIKE '%'||$2||'%' ESCAPE '\' OR product.name ILIKE '%'||$2||'%' ESCAPE '\')
AND ($4='' OR ` + audiencePromotionStatus + `=$4)`

// CountAdminPromotions applique exactement le statut temporel et l'audience de
// la page Promotions, avec le même instant logique fourni par l'appelant.
func CountAdminPromotions(ctx context.Context, db AdminAudienceCounterDB, input AdminListInput) (int64, error) {
	search := escapePromotionLike(strings.TrimSpace(input.Search))
	var total int64
	if err := db.QueryRow(ctx, `SELECT COUNT(*)`+adminAudiencePromotionWhere, input.Audience, search, input.Now, input.Status).Scan(&total); err != nil {
		return 0, repositoryError("audience list count", err)
	}
	return total, nil
}

func (r *Repository) ListAdminForAudience(ctx context.Context, input AdminListInput) (AdminListResult, error) {
	queryDB, ok := r.db.(rowsDB)
	if !ok {
		return AdminListResult{}, repositoryError("audience list", errors.New("query unsupported"))
	}
	search := escapePromotionLike(strings.TrimSpace(input.Search))
	var result AdminListResult
	var err error
	if result.Total, err = CountAdminPromotions(ctx, r.db, input); err != nil {
		return result, err
	}
	rows, err := queryDB.Query(ctx, `SELECT publication.product_id,product.reference,product.name,
category.name,subcategory.name,publication.price_cents,promotion.id,promotion.promotional_price_cents,
promotion.minimum_quantity,promotion.starts_at,promotion.ends_at,promotion.active,promotion.created_at,promotion.updated_at,`+audiencePromotionStatus+adminAudiencePromotionWhere+`
ORDER BY COALESCE(promotion.updated_at,publication.updated_at) DESC,publication.id DESC LIMIT $5 OFFSET $6`, input.Audience, search, input.Now, input.Status, input.Limit, (input.Page-1)*input.Limit)
	if err != nil {
		return result, repositoryError("audience list rows", err)
	}
	defer rows.Close()
	result.Items = []AdminPromotionListItem{}
	for rows.Next() {
		var item AdminPromotionListItem
		var promotionID *int64
		var price *int32
		var minimumQuantity *int32
		var startsAt, endsAt, createdAt, updatedAt *time.Time
		var active *bool
		if err := rows.Scan(&item.ProductID, &item.ProductReference, &item.ProductName, &item.CategoryName,
			&item.SubcategoryName, &item.NormalPriceCents, &promotionID, &price, &minimumQuantity, &startsAt, &endsAt,
			&active, &createdAt, &updatedAt, &item.Status); err != nil {
			return result, repositoryError("audience list scan", err)
		}
		if promotionID != nil {
			item.Promotion = &Promotion{ID: *promotionID, ProductID: item.ProductID, PromotionalPriceCents: *price,
				MinimumQuantity: minimumQuantity, StartsAt: startsAt, EndsAt: endsAt, Active: *active, CreatedAt: *createdAt, UpdatedAt: *updatedAt}
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

func (r *Repository) CreateAdminForAudience(ctx context.Context, input AdminCreateInput) (AdminPromotion, error) {
	// La Promotion appartient à la Publication de l'audience demandée. Verrouiller
	// cette Publication fournit son prix normal et empêche une création rattachée
	// au bon Product mais au mauvais catalogue.
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminPromotion{}, repositoryError("audience create begin", err)
	}
	defer tx.Rollback(ctx)
	var publicationID int64
	var reference, name string
	var normalPrice int32
	if err = tx.QueryRow(ctx, `SELECT publication.id,product.reference,product.name,publication.price_cents
FROM catalog_product_publications publication JOIN products product ON product.id=publication.product_id
WHERE publication.product_id=$1 AND publication.customer_type=$2 FOR UPDATE OF publication`, input.ProductID, input.Audience).
		Scan(&publicationID, &reference, &name, &normalPrice); errors.Is(err, pgx.ErrNoRows) {
		return AdminPromotion{}, ErrProductNotFound
	} else if err != nil {
		return AdminPromotion{}, repositoryError("audience create publication", err)
	}
	if input.PromotionalPriceCents >= normalPrice {
		return AdminPromotion{}, ErrPromotionPriceConflict
	}
	var item AdminPromotion
	err = tx.QueryRow(ctx, `INSERT INTO catalog_product_promotions(publication_id,promotional_price_cents,minimum_quantity,starts_at,ends_at,active)
VALUES($1,$2,$3,$4,$5,$6) RETURNING id,$7::bigint,promotional_price_cents,minimum_quantity,starts_at,ends_at,active,created_at,updated_at`,
		publicationID, input.PromotionalPriceCents, input.MinimumQuantity, input.StartsAt, input.EndsAt, input.Active, input.ProductID).
		Scan(&item.ID, &item.ProductID, &item.PromotionalPriceCents, &item.MinimumQuantity, &item.StartsAt, &item.EndsAt, &item.Active, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if isConstraint(err, "23505", "uq_catalog_product_promotions_publication") {
			return AdminPromotion{}, ErrPromotionExists
		}
		return AdminPromotion{}, mapWriteError("audience create", err)
	}
	item.ProductReference, item.ProductName, item.NormalPriceCents = reference, name, normalPrice
	if err = tx.Commit(ctx); err != nil {
		return AdminPromotion{}, repositoryError("audience create commit", err)
	}
	return item, nil
}

func (r *Repository) UpdateAdminForAudience(ctx context.Context, audience catalogaudience.Audience, id int64, input AdminUpdateInput) (AdminPromotion, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return AdminPromotion{}, repositoryError("audience update begin", err)
	}
	defer tx.Rollback(ctx)
	var item AdminPromotion
	var publicationID int64
	if err = tx.QueryRow(ctx, `SELECT promotion.id,publication.id,publication.product_id,promotion.promotional_price_cents,promotion.minimum_quantity,
promotion.starts_at,promotion.ends_at,promotion.active,promotion.created_at,promotion.updated_at,
product.reference,product.name,publication.price_cents
FROM catalog_product_promotions promotion
JOIN catalog_product_publications publication ON publication.id=promotion.publication_id
JOIN products product ON product.id=publication.product_id
WHERE promotion.id=$1 AND publication.customer_type=$2 FOR UPDATE OF publication,promotion`, id, audience).
		Scan(&item.ID, &publicationID, &item.ProductID, &item.PromotionalPriceCents, &item.MinimumQuantity, &item.StartsAt, &item.EndsAt,
			&item.Active, &item.CreatedAt, &item.UpdatedAt, &item.ProductReference, &item.ProductName, &item.NormalPriceCents); errors.Is(err, pgx.ErrNoRows) {
		return AdminPromotion{}, ErrPromotionNotFound
	} else if err != nil {
		return AdminPromotion{}, repositoryError("audience update lock", err)
	}
	if input.PromotionalPriceCents >= item.NormalPriceCents {
		return AdminPromotion{}, ErrPromotionPriceConflict
	}
	if !input.MinimumQuantityPresent && input.MinimumQuantity == nil {
		input.MinimumQuantity = item.MinimumQuantity
	}
	if err = tx.QueryRow(ctx, `UPDATE catalog_product_promotions SET promotional_price_cents=$2,minimum_quantity=$3,starts_at=$4,ends_at=$5,active=$6,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=$1
RETURNING promotional_price_cents,minimum_quantity,starts_at,ends_at,active,created_at,updated_at`, id, input.PromotionalPriceCents, input.MinimumQuantity, input.StartsAt, input.EndsAt, input.Active).
		Scan(&item.PromotionalPriceCents, &item.MinimumQuantity, &item.StartsAt, &item.EndsAt, &item.Active, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return AdminPromotion{}, mapWriteError("audience update", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return AdminPromotion{}, repositoryError("audience update commit", err)
	}
	return item, nil
}

func (r *Repository) DisableAdminForAudience(ctx context.Context, audience catalogaudience.Audience, id int64) error {
	var found int64
	err := r.db.QueryRow(ctx, `UPDATE catalog_product_promotions promotion SET active=FALSE,updated_at=GREATEST(NOW(),promotion.updated_at+INTERVAL '1 microsecond')
FROM catalog_product_publications publication WHERE promotion.id=$1 AND publication.id=promotion.publication_id
AND publication.customer_type=$2 RETURNING promotion.id`, id, audience).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPromotionNotFound
	}
	if err != nil {
		return repositoryError("audience disable", err)
	}
	return nil
}
