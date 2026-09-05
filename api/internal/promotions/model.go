// Package promotions fournit la persistance des promotions produit V1.
package promotions

import "time"

// Promotion représente exactement une ligne de product_promotions.
// Ce modèle interne ne définit aucun contrat JSON et ne calcule pas effective.
type Promotion struct {
	ID                    int64
	ProductID             int64
	PromotionalPriceCents int32
	StartsAt              *time.Time
	EndsAt                *time.Time
	Active                bool
	CreatedAt             time.Time
	UpdatedAt             time.Time
}
