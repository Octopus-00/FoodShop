// Package products fournit les modèles de persistance et le repository Products.
package products

import "time"

// Product représente exactement une ligne de products. Les valeurs NUMERIC sont
// des chaînes décimales afin de préserver leur précision sans passer par float64.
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
	ImagePath        *string
	TaxCategoryID    int64
	MinimumStock     string
	Active           bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// AdminProduct complète le produit avec les libellés et le stock nécessaires
// à une lecture d'administration. Ce modèle interne n'est pas un DTO HTTP.
type AdminProduct struct {
	Product
	CategoryName    string
	SubcategoryName string
	TaxCategoryName string
	TaxRate         string
	CurrentStock    string
}

// CreateParams contient des valeurs déjà normalisées et validées par le Service.
// ImagePath est absent : le CREATE standard stocke toujours NULL.
type CreateParams struct {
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
	TaxCategoryID    int64
	MinimumStock     string
	Active           bool
	InitialStock     string
	CreatedBy        *int64
}

// UpdateParams exclut volontairement référence, image, stock et promotions.
type UpdateParams struct {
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
	TaxCategoryID    int64
	MinimumStock     string
	Active           bool
}

type ListParams struct {
	Search string
	Page   int
	Limit  int
}

type ListResult struct {
	Items []AdminProduct
	Total int64
}

// TaxCategory expose au Service les faits nécessaires à sa décision métier.
// Elle appartient au Product commun : ses publications INDIVIDUAL et COMPANY
// partagent donc la catégorie fiscale dont le taux servira aux calculs ultérieurs.
type TaxCategory struct {
	ID     int64
	Name   string
	Rate   string
	Active bool
}
