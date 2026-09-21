package products

import (
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
)

func importFixture() (ProductImportDocument, productImportSnapshot) {
	version := time.Date(2026, 9, 21, 10, 0, 0, 123000000, time.UTC)
	quantity, content, contentUnit, origin := "1.5", "500", "G", "CH"
	publication := ProductImportPublication{Audience: catalogaudience.Individual, CategoryID: 10, SubcategoryID: 11, PriceCents: 500, Active: true}
	document := ProductImportDocument{SchemaVersion: 1, ProductCount: 1, Products: []ProductImportProduct{{
		ID: 1, Reference: "P000001", ExpectedUpdatedAt: version, Name: "Produit", Unit: "BOUTEILLE",
		UnitQuantity: &quantity, UnitContentValue: &content, UnitContentUnit: &contentUnit, Origin: &origin,
		TaxCategoryID: 3, MinimumStock: "1.500", Publications: []ProductImportPublication{publication},
	}}}
	snapshot := productImportSnapshot{
		Products: map[int64]productImportCurrent{1: {ID: 1, Reference: "P000001", UpdatedAt: version, Name: "Produit", Unit: "BOUTEILLE",
			UnitQuantity: stringPointer("1.500"), UnitContentValue: stringPointer("500.000"), UnitContentUnit: stringPointer("G"), Origin: stringPointer("CH"),
			TaxCategoryID: 3, MinimumStock: "1.5", Publications: map[catalogaudience.Audience]ProductImportPublication{catalogaudience.Individual: publication}}},
		TaxCategories: map[int64]bool{3: false, 4: true, 5: false},
		Taxonomy: map[productImportTaxonomyKey]bool{
			{Audience: catalogaudience.Individual, CategoryID: 10, SubcategoryID: 11}: false,
			{Audience: catalogaudience.Individual, CategoryID: 20, SubcategoryID: 21}: true,
			{Audience: catalogaudience.Individual, CategoryID: 30, SubcategoryID: 31}: false,
		},
		PromotionPrices: map[productImportPublicationKey]int32{},
	}
	return document, snapshot
}

func TestBuildProductImportPlanRoundTripAndIdempotence(t *testing.T) {
	document, snapshot := importFixture()
	document.Products[0].ExpectedUpdatedAt = document.Products[0].ExpectedUpdatedAt.Add(-time.Hour)
	plan := buildProductImportPlan(document, snapshot)
	if !plan.Valid || plan.Summary != (ProductImportSummary{Total: 1, Unchanged: 1}) || len(plan.Changes) != 0 || len(plan.Errors) != 0 {
		t.Fatalf("round-trip inchangé invalide: %+v", plan)
	}

	// Les valeurs décimales de formes différentes restent identiques après
	// normalisation métier.
	document.Products[0].UnitQuantity = stringPointer("1.500")
	document.Products[0].MinimumStock = "1.500"
	plan = buildProductImportPlan(document, snapshot)
	if !plan.Valid || plan.Summary.Unchanged != 1 {
		t.Fatalf("équivalence décimale perdue: %+v", plan)
	}
}

func TestBuildProductImportPlanChangePathsAndStalePrecedence(t *testing.T) {
	document, snapshot := importFixture()
	document.Products[0].Name = "Nouveau nom"
	document.Products[0].Publications[0].Active = false
	document.Products[0].ExpectedUpdatedAt = document.Products[0].ExpectedUpdatedAt.Add(-time.Second)
	plan := buildProductImportPlan(document, snapshot)
	if plan.Valid || !plan.HasStale || plan.Summary.Updated != 1 || len(plan.Changes) != 1 || len(plan.Errors) != 1 || plan.Errors[0].Code != "stale_product" {
		t.Fatalf("plan stale incorrect: %+v", plan)
	}
	want := map[string]bool{"name": true, "publications[INDIVIDUAL].active": true}
	for _, field := range plan.Changes[0].Fields {
		delete(want, field)
	}
	if len(want) != 0 {
		t.Fatalf("chemins de changement absents: %+v", plan.Changes[0].Fields)
	}
}

func TestBuildProductImportPlanOmissionsAreNotDeletes(t *testing.T) {
	document, snapshot := importFixture()
	document.Products[0].Publications = []ProductImportPublication{}
	plan := buildProductImportPlan(document, snapshot)
	if !plan.Valid || plan.Summary.Unchanged != 1 {
		t.Fatalf("publication omise traitée comme suppression: %+v", plan)
	}
	document.Products = []ProductImportProduct{}
	plan = buildProductImportPlan(document, snapshot)
	if !plan.Valid || plan.Summary.Total != 0 || len(plan.Changes) != 0 {
		t.Fatalf("produit omis traité comme suppression: %+v", plan)
	}
}

func TestBuildProductImportPlanLegacyRoundTripOnly(t *testing.T) {
	document, snapshot := importFixture()
	document.Products[0].Unit = "G"
	snapshotProduct := snapshot.Products[1]
	snapshotProduct.Unit = "G"
	snapshot.Products[1] = snapshotProduct
	plan := buildProductImportPlan(document, snapshot)
	if !plan.Valid || plan.Summary.Unchanged != 1 {
		t.Fatalf("legacy inchangé refusé: %+v", plan)
	}
	document.Products[0].Name = "Modification"
	plan = buildProductImportPlan(document, snapshot)
	if plan.Valid || len(plan.Errors) != 1 || plan.Errors[0].Code != "invalid_unit" {
		t.Fatalf("mutation legacy acceptée: %+v", plan)
	}
}

func TestBuildProductImportPlanIdentityAndPublicationErrors(t *testing.T) {
	tests := []struct {
		name, code string
		mutate     func(*ProductImportDocument, *productImportSnapshot)
	}{
		{"unknown_product", "unknown_product", func(d *ProductImportDocument, _ *productImportSnapshot) { d.Products[0].ID = 99 }},
		{"reference_mismatch", "reference_mismatch", func(d *ProductImportDocument, _ *productImportSnapshot) { d.Products[0].Reference = "OTHER" }},
		{"duplicate_audience", "duplicate_audience", func(d *ProductImportDocument, _ *productImportSnapshot) {
			d.Products[0].Publications = append(d.Products[0].Publications, d.Products[0].Publications[0])
		}},
		{"unknown_publication", "unknown_publication", func(d *ProductImportDocument, _ *productImportSnapshot) {
			d.Products[0].Publications[0].Audience = catalogaudience.Company
		}},
		{"duplicate_product_id", "duplicate_product_id", func(d *ProductImportDocument, _ *productImportSnapshot) {
			d.Products = append(d.Products, d.Products[0])
		}},
		{"duplicate_reference", "duplicate_reference", func(d *ProductImportDocument, s *productImportSnapshot) {
			second := d.Products[0]
			second.ID = 2
			d.Products = append(d.Products, second)
			current := s.Products[1]
			current.ID = 2
			s.Products[2] = current
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document, snapshot := importFixture()
			test.mutate(&document, &snapshot)
			plan := buildProductImportPlan(document, snapshot)
			if plan.Valid || !containsImportError(plan.Errors, test.code) {
				t.Fatalf("erreur %s absente: %+v", test.code, plan)
			}
		})
	}
}

func TestBuildProductImportPlanSharedNormalization(t *testing.T) {
	t.Run("null_and_empty_are_equivalent", func(t *testing.T) {
		document, snapshot := importFixture()
		empty := ""
		document.Products[0].Detail = &empty
		document.Products[0].Origin = &empty
		current := snapshot.Products[1]
		current.Detail = nil
		current.Origin = nil
		snapshot.Products[1] = current
		plan := buildProductImportPlan(document, snapshot)
		if !plan.Valid || plan.Summary.Unchanged != 1 {
			t.Fatalf("normalisation null/chaîne vide incorrecte: %+v", plan)
		}
	})

	t.Run("kg_requires_package_weight", func(t *testing.T) {
		document, snapshot := importFixture()
		document.Products[0].Unit = "KG"
		document.Products[0].UnitQuantity = nil
		document.Products[0].UnitContentValue = nil
		document.Products[0].UnitContentUnit = nil
		document.Products[0].WeightKg = nil
		plan := buildProductImportPlan(document, snapshot)
		if plan.Valid || !containsImportError(plan.Errors, "invalid_value") {
			t.Fatalf("KG sans poids accepté: %+v", plan)
		}

		weight := "1.500"
		document.Products[0].WeightKg = &weight
		plan = buildProductImportPlan(document, snapshot)
		if !plan.Valid || plan.Summary.Updated != 1 {
			t.Fatalf("KG PACKAGE_V2 valide refusé: %+v", plan)
		}
	})
}

func TestBuildProductImportPlanTaxTaxonomyPromotionAndActive(t *testing.T) {
	t.Run("historical_inactive_unchanged", func(t *testing.T) {
		document, snapshot := importFixture()
		plan := buildProductImportPlan(document, snapshot)
		if !plan.Valid {
			t.Fatalf("relations historiques inchangées refusées: %+v", plan)
		}
	})
	t.Run("new_inactive_tax", func(t *testing.T) {
		document, snapshot := importFixture()
		document.Products[0].TaxCategoryID = 5
		plan := buildProductImportPlan(document, snapshot)
		if plan.Valid || !containsImportError(plan.Errors, "inactive_tax_category") {
			t.Fatalf("taxe inactive acceptée: %+v", plan)
		}
	})
	t.Run("new_inactive_taxonomy", func(t *testing.T) {
		document, snapshot := importFixture()
		document.Products[0].Publications[0].CategoryID, document.Products[0].Publications[0].SubcategoryID = 30, 31
		plan := buildProductImportPlan(document, snapshot)
		if plan.Valid || !containsImportError(plan.Errors, "inactive_taxonomy") {
			t.Fatalf("taxonomie inactive acceptée: %+v", plan)
		}
	})
	t.Run("promotion_price", func(t *testing.T) {
		document, snapshot := importFixture()
		document.Products[0].Publications[0].PriceCents = 400
		snapshot.PromotionPrices[productImportPublicationKey{ProductID: 1, Audience: catalogaudience.Individual}] = 450
		plan := buildProductImportPlan(document, snapshot)
		if plan.Valid || !containsImportError(plan.Errors, "promotion_price_conflict") {
			t.Fatalf("conflit promotion absent: %+v", plan)
		}
	})
	t.Run("active_change", func(t *testing.T) {
		document, snapshot := importFixture()
		document.Products[0].Publications[0].Active = false
		plan := buildProductImportPlan(document, snapshot)
		if !plan.Valid || plan.Summary.Updated != 1 || plan.Changes[0].Fields[0] != "publications[INDIVIDUAL].active" {
			t.Fatalf("active non détecté: %+v", plan)
		}
	})
}

func TestBuildProductImportPlanErrorLimit(t *testing.T) {
	document, snapshot := importFixture()
	document.Products = make([]ProductImportProduct, 110)
	for index := range document.Products {
		document.Products[index] = ProductImportProduct{ID: int64(index + 100), Reference: "missing-" + formatIndex(index)}
	}
	plan := buildProductImportPlan(document, snapshot)
	if plan.Valid || len(plan.Errors) != maxProductImportErrors || !plan.ErrorsTruncated {
		t.Fatalf("limite erreurs incorrecte: count=%d truncated=%v", len(plan.Errors), plan.ErrorsTruncated)
	}
}

func containsImportError(errors []ProductImportError, code string) bool {
	for _, item := range errors {
		if item.Code == code {
			return true
		}
	}
	return false
}
