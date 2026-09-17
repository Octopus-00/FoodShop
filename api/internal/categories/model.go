// Package categories fournit le modèle métier et la persistance des catégories.
package categories

import "time"

// Category représente une ligne de la table categories.
// Ce modèle interne n'est pas un DTO HTTP : il ne porte donc aucun tag JSON.
type Category struct {
	ID           int64
	Name         string
	Active       bool
	DisplayOrder int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
