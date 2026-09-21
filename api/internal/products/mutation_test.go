package products

import (
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/catalogaudience"
)

func validProductMutation() productMutationInput {
	contentValue, contentUnit := " 1.500 ", " L "
	return productMutationInput{
		Core: productCoreMutationInput{
			Name: " Produit ", Detail: stringPointer(" Détail "), Unit: " BOUTEILLE ",
			UnitContentValue: &contentValue, UnitContentUnit: &contentUnit,
			Origin: stringPointer(" CH "), TaxCategoryID: 3, MinimumStock: " 0.000 ",
		},
		Publication: publicationMutationInput{Audience: catalogaudience.Individual, CategoryID: 1, SubcategoryID: 2, PriceCents: 450, Active: true},
	}
}

func TestNormalizeProductMutationPreservesCreateEditContract(t *testing.T) {
	input := validProductMutation()
	result, err := normalizeProductMutation(input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "Produit" || result.Detail == nil || *result.Detail != "Détail" ||
		result.Origin == nil || *result.Origin != "CH" || result.Unit != "BOUTEILLE" ||
		result.UnitContentValue == nil || *result.UnitContentValue != "1.500" ||
		result.UnitContentUnit == nil || *result.UnitContentUnit != "L" ||
		result.MinimumStock != "0.000" || result.CategoryID != 1 || result.SubcategoryID != 2 ||
		result.PriceCents != 450 || result.TaxCategoryID != 3 || !result.Active {
		t.Fatalf("normalisation commune incorrecte: %+v", result)
	}
}

func TestNormalizeProductMutationPackageAndUnicodeContract(t *testing.T) {
	weight := "1.500"
	kg := validProductMutation()
	kg.Core.Unit, kg.Core.WeightKg = "KG", &weight
	kg.Core.UnitContentValue, kg.Core.UnitContentUnit = nil, nil
	kg.Core.Name = strings.Repeat("é", 255)
	if _, err := normalizeProductMutation(kg); err != nil {
		t.Fatalf("KG ou nom Unicode valide refusé: %v", err)
	}

	for _, test := range []struct {
		name   string
		mutate func(*productMutationInput)
	}{
		{"kg_without_weight", func(input *productMutationInput) { input.Core.Unit = "KG"; input.Core.WeightKg = nil }},
		{"legacy_primary_unit", func(input *productMutationInput) { input.Core.Unit = "G" }},
		{"content_pair", func(input *productMutationInput) { input.Core.UnitContentUnit = nil }},
		{"decimal_scale", func(input *productMutationInput) { input.Core.MinimumStock = "1.0001" }},
		{"unicode_limit", func(input *productMutationInput) { input.Core.Name = strings.Repeat("é", 256) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := validProductMutation()
			test.mutate(&input)
			if _, err := normalizeProductMutation(input); !errors.Is(err, ErrValidation) {
				t.Fatalf("mutation invalide acceptée: %v", err)
			}
		})
	}
}

func stringPointer(value string) *string { return &value }
