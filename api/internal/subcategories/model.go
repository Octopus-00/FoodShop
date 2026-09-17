// Package subcategories fournit le modèle métier et la persistance des sous-catégories.
package subcategories

import "time"

// Subcategory représente une ligne de la table subcategories.
// Ce modèle interne n'est pas un DTO HTTP : il ne porte donc aucun tag JSON.
type Subcategory struct {
	ID           int64
	CategoryID   int64
	Name         string
	Active       bool
	DisplayOrder int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
