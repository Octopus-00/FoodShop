// Package catalog fournit les lectures PostgreSQL propres au catalogue client.
// Ses modèles sont internes : ils ne définissent encore aucun contrat JSON.
package catalog

import (
	"foodshop/api/internal/orders"
	"foodshop/api/internal/promotions"
)

// Category représente une catégorie visible et ses sous-catégories visibles.
type Category struct {
	ID            int64
	Name          string
	IconKey       string
	Subcategories []Subcategory
}

type Subcategory struct {
	ID   int64
	Name string
}

// Product est la projection vendable d'une Publication visible pour une audience,
// pas le modèle de configuration Admin complet. Les NUMERIC restent des chaînes
// exactes et le Repository ne décide ni de la promotion effective, ni des prix TTC.
type Product struct {
	ID               int64
	Reference        string
	Name             string
	Detail           *string
	CategoryID       int64
	SubcategoryID    int64
	PriceCents       int32
	Unit             string
	UnitQuantity     *string
	UnitContentValue *string
	UnitContentUnit  *string
	WeightKg         *string
	Origin           *string
	TaxRate          orders.VATRate
	HasPositiveStock bool
	HasImage         bool
	ImagePath        *string
	Promotion        *promotions.Promotion
}

type ProductFilter struct {
	CategoryID    *int64
	SubcategoryID *int64
	Query         string
	Page          int
	Limit         int
}

type ProductPage struct {
	Items []Product
	Total int64
}
