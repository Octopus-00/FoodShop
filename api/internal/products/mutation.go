package products

import (
	"strings"

	"foodshop/api/internal/catalogaudience"
)

// productCoreMutationInput rassemble les champs physiques modifiables d'un
// Product. Il reste indépendant des transports HTTP/JSON et des identités
// propres aux opérations Create ou Update.
type productCoreMutationInput struct {
	Name             string
	Detail           *string
	Unit             string
	UnitQuantity     *string
	UnitContentValue *string
	UnitContentUnit  *string
	WeightKg         *string
	Origin           *string
	TaxCategoryID    int64
	MinimumStock     string
}

// publicationMutationInput contient uniquement l'état propre à un catalogue.
// L'audience est portée par les wrappers métier actuels, qui la valident avant
// d'appeler cette normalisation commune.
type publicationMutationInput struct {
	Audience      catalogaudience.Audience
	CategoryID    int64
	SubcategoryID int64
	PriceCents    int32
	Active        bool
}

// Un Product porte l'identité et les caractéristiques communes de l'article ;
// sa Publication porte la taxonomie, le prix et la visibilité propres à une
// audience. Cette commande les réunit seulement pour valider une mutation Admin.
type productMutationInput struct {
	Core        productCoreMutationInput
	Publication publicationMutationInput
}

// productMutationFromFields adapte les commandes Create/Edit existantes au
// modèle commun sans imposer à ces commandes des champs d'identité artificiels.
func productMutationFromFields(audience catalogaudience.Audience, name string, detail *string, categoryID, subcategoryID int64, price int32,
	unit string, quantity, contentValue, contentUnit, weight, origin *string,
	taxCategoryID int64, minimumStock string, active bool) productMutationInput {
	return productMutationInput{
		Core: productCoreMutationInput{
			Name: name, Detail: detail, Unit: unit, UnitQuantity: quantity,
			UnitContentValue: contentValue, UnitContentUnit: contentUnit,
			WeightKg: weight, Origin: origin, TaxCategoryID: taxCategoryID,
			MinimumStock: minimumStock,
		},
		Publication: publicationMutationInput{
			Audience: audience, CategoryID: categoryID, SubcategoryID: subcategoryID,
			PriceCents: price, Active: active,
		},
	}
}

// normalizeProductMutation est l'autorité pure partagée par Create et Edit.
// Les validations dépendant de PostgreSQL (taxe et taxonomie) restent dans le
// Service afin de préserver exactement les politiques actuelles.
func normalizeProductMutation(input productMutationInput) (UpdateParams, error) {
	core, publication := input.Core, input.Publication
	if !catalogaudience.Valid(publication.Audience) {
		return UpdateParams{}, invalid("customer_type", "is invalid")
	}
	name, err := requiredText("name", core.Name, 255)
	if err != nil {
		return UpdateParams{}, err
	}
	detail, err := optionalText("detail", core.Detail, 255)
	if err != nil {
		return UpdateParams{}, err
	}
	origin, err := optionalText("origin", core.Origin, 100)
	if err != nil {
		return UpdateParams{}, err
	}
	unit := strings.Trim(core.Unit, " ")
	if !validProductUnit(unit) {
		return UpdateParams{}, invalid("unit", "is not supported")
	}
	if publication.PriceCents <= 0 {
		return UpdateParams{}, invalid("price_cents", "must be greater than zero")
	}
	quantity, err := optionalDecimal("unit_quantity", core.UnitQuantity, true)
	if err != nil {
		return UpdateParams{}, err
	}
	contentValue, err := optionalDecimal("unit_content_value", core.UnitContentValue, true)
	if err != nil {
		return UpdateParams{}, err
	}
	weight, err := optionalDecimal("weight_kg", core.WeightKg, true)
	if err != nil {
		return UpdateParams{}, err
	}
	// Pour un produit vendu au kg, weight_kg est le poids exact en kg d'un
	// conditionnement. Il participe au pricing PACKAGE_V2. Pour les unités
	// discrètes, il reste une caractéristique logistique facultative.
	if unit == "KG" && weight == nil {
		return UpdateParams{}, invalid("weight_kg", "is required for KG products")
	}
	contentUnit, err := optionalUnit("unit_content_unit", core.UnitContentUnit)
	if err != nil {
		return UpdateParams{}, err
	}
	if (contentValue == nil) != (contentUnit == nil) {
		return UpdateParams{}, invalid("unit_content", "value and unit must be provided together")
	}
	minimumStock, err := decimal("minimum_stock", core.MinimumStock, true, false)
	if err != nil {
		return UpdateParams{}, err
	}
	if core.TaxCategoryID <= 0 {
		return UpdateParams{}, invalid("tax_category_id", "must be greater than zero")
	}
	return UpdateParams{
		Name: name, Detail: detail, CategoryID: publication.CategoryID,
		SubcategoryID: publication.SubcategoryID, PriceCents: publication.PriceCents,
		Unit: unit, UnitQuantity: quantity, UnitContentValue: contentValue,
		UnitContentUnit: contentUnit, WeightKg: weight, Origin: origin,
		TaxCategoryID: core.TaxCategoryID, MinimumStock: minimumStock,
		Active: publication.Active,
	}, nil
}
