package products

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
)

const productImportV2ParserFixture = `{"schema_version":2,"product_count":1,"products":[{"operation":"create","import_id":"parser-1","name":"Produit","detail":null,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"0","publications":[{"customer_type":"INDIVIDUAL","category_id":"10","subcategory_id":"11","price_cents":500,"active":true}]}]}`

func productImportV2Snapshot() productImportSnapshot {
	return productImportSnapshot{
		Products:      map[int64]productImportCurrent{},
		TaxCategories: map[int64]bool{3: true, 4: false},
		Taxonomy: map[productImportTaxonomyKey]bool{
			{Audience: catalogaudience.Individual, CategoryID: 10, SubcategoryID: 11}: true,
			{Audience: catalogaudience.Company, CategoryID: 20, SubcategoryID: 21}:    true,
			{Audience: catalogaudience.Individual, CategoryID: 30, SubcategoryID: 31}: false,
		},
		PromotionPrices: map[productImportPublicationKey]int32{},
	}
}

func productImportV2Create(importID string, audiences ...catalogaudience.Audience) ProductImportProduct {
	product := ProductImportProduct{
		Operation: productImportOperationCreate, ImportID: importID, Name: "Nouveau produit", Unit: "PIECE",
		TaxCategoryID: 3, MinimumStock: "0", identity: productImportIdentityPresence{ImportID: true},
		Publications: make([]ProductImportPublication, len(audiences)),
	}
	for index, audience := range audiences {
		categoryID, subcategoryID := int64(10), int64(11)
		if audience == catalogaudience.Company {
			categoryID, subcategoryID = 20, 21
		}
		product.Publications[index] = ProductImportPublication{
			Audience: audience, CategoryID: categoryID, SubcategoryID: subcategoryID, PriceCents: 500, Active: true,
		}
	}
	return product
}

func TestBuildProductImportPlanV2CreatesForSupportedAudiences(t *testing.T) {
	for _, test := range []struct {
		name      string
		audiences []catalogaudience.Audience
	}{
		{"individual", []catalogaudience.Audience{catalogaudience.Individual}},
		{"company", []catalogaudience.Audience{catalogaudience.Company}},
		{"both_reordered", []catalogaudience.Audience{catalogaudience.Company, catalogaudience.Individual}},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{productImportV2Create("create-1", test.audiences...)}}
			plan := buildProductImportPlan(document, productImportV2Snapshot())
			if !plan.Valid || plan.Summary != (ProductImportSummary{Total: 1, Created: 1}) || len(plan.Operations) != 1 {
				t.Fatalf("plan Create incorrect: %+v", plan)
			}
			operation := plan.Operations[0]
			if operation.Operation != productImportOperationCreate || operation.ImportID != "create-1" || operation.Name != "Nouveau produit" || len(operation.CustomerTypes) != len(test.audiences) {
				t.Fatalf("preview Create incorrecte: %+v", operation)
			}
			if len(operation.CustomerTypes) == 2 && (operation.CustomerTypes[0] != catalogaudience.Individual || operation.CustomerTypes[1] != catalogaudience.Company) {
				t.Fatalf("ordre audiences non déterministe: %+v", operation.CustomerTypes)
			}
		})
	}
}

func TestProductImportV2ParserPreservesStructuredIdentityErrors(t *testing.T) {
	for _, test := range []struct {
		name, body, path, code string
	}{
		{"create_id_null", strings.Replace(productImportV2ParserFixture, `"import_id":"parser-1"`, `"import_id":"parser-1","id":null`, 1), "products[0].id", "forbidden_create_field"},
		{"create_reference_null", strings.Replace(productImportV2ParserFixture, `"import_id":"parser-1"`, `"import_id":"parser-1","reference":null`, 1), "products[0].reference", "forbidden_create_field"},
		{"create_version_null", strings.Replace(productImportV2ParserFixture, `"import_id":"parser-1"`, `"import_id":"parser-1","expected_updated_at":null`, 1), "products[0].expected_updated_at", "forbidden_create_field"},
		{"missing_operation", strings.Replace(productImportV2ParserFixture, `"operation":"create",`, ``, 1), "products[0].operation", "invalid_operation"},
	} {
		t.Run(test.name, func(t *testing.T) {
			document, failure := toProductImportDocument([]byte(test.body), true)
			if failure != nil {
				t.Fatalf("erreur transport inattendue: %+v", failure)
			}
			plan := buildProductImportPlan(document, productImportV2Snapshot())
			if plan.Valid || !hasImportErrorAt(plan.Errors, test.path, test.code) {
				t.Fatalf("erreur structurée absente: %+v", plan)
			}
		})
	}
}

func TestProductImportV2RejectsMoreThanTenThousandProducts(t *testing.T) {
	const product = `{"operation":"create","import_id":"item","name":"Produit","detail":null,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"0","publications":[{"customer_type":"INDIVIDUAL","category_id":"10","subcategory_id":"11","price_cents":500,"active":true}]}`
	products := strings.TrimSuffix(strings.Repeat(product+",", maxProductImportProducts+1), ",")
	body := fmt.Sprintf(`{"schema_version":2,"product_count":%d,"products":[%s]}`, maxProductImportProducts+1, products)
	if _, failure := toProductImportDocument([]byte(body), true); failure == nil || failure.code != "invalid_request" {
		t.Fatalf("document V2 au-delà de 10 000 accepté: %+v", failure)
	}
}

func TestBuildProductImportPlanV2IdentityRules(t *testing.T) {
	tests := []struct {
		name, code string
		mutate     func(*ProductImportProduct)
	}{
		{"missing_import_id", "invalid_import_id", func(product *ProductImportProduct) { product.identity.ImportID = false }},
		{"invalid_import_id", "invalid_import_id", func(product *ProductImportProduct) { product.ImportID = "bad id" }},
		{"long_import_id", "invalid_import_id", func(product *ProductImportProduct) { product.ImportID = "a" + strings.Repeat("x", 64) }},
		{"create_id", "forbidden_create_field", func(product *ProductImportProduct) { product.identity.ID = true }},
		{"create_reference", "forbidden_create_field", func(product *ProductImportProduct) { product.identity.Reference = true }},
		{"create_version", "forbidden_create_field", func(product *ProductImportProduct) { product.identity.ExpectedUpdatedAt = true }},
		{"unknown_operation", "invalid_operation", func(product *ProductImportProduct) { product.Operation = "delete" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			product := productImportV2Create("create-1", catalogaudience.Individual)
			test.mutate(&product)
			plan := buildProductImportPlan(ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{product}}, productImportV2Snapshot())
			if plan.Valid || !containsImportError(plan.Errors, test.code) || plan.Summary.Created != 0 {
				t.Fatalf("règle identité %s absente: %+v", test.name, plan)
			}
		})
	}

	first := productImportV2Create("duplicate", catalogaudience.Individual)
	second := productImportV2Create("duplicate", catalogaudience.Company)
	plan := buildProductImportPlan(ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{first, second}}, productImportV2Snapshot())
	if plan.Valid || plan.Summary.Created != 0 || countImportErrors(plan.Errors, "duplicate_import_id") != 2 {
		t.Fatalf("import_id dupliqué non refusé sur les deux opérations: %+v", plan)
	}
}

func TestBuildProductImportPlanV2CreateBusinessRules(t *testing.T) {
	tests := []struct {
		name, code string
		mutate     func(*ProductImportProduct, *productImportSnapshot)
	}{
		{"no_publication", "invalid_publication_count", func(product *ProductImportProduct, _ *productImportSnapshot) { product.Publications = nil }},
		{"three_publications", "invalid_publication_count", func(product *ProductImportProduct, _ *productImportSnapshot) {
			product.Publications = append(product.Publications, product.Publications[0], product.Publications[0])
		}},
		{"duplicate_audience", "duplicate_audience", func(product *ProductImportProduct, _ *productImportSnapshot) {
			product.Publications = append(product.Publications, product.Publications[0])
		}},
		{"unknown_tax", "unknown_tax_category", func(product *ProductImportProduct, _ *productImportSnapshot) { product.TaxCategoryID = 99 }},
		{"inactive_tax", "inactive_tax_category", func(product *ProductImportProduct, _ *productImportSnapshot) { product.TaxCategoryID = 4 }},
		{"unknown_taxonomy", "unknown_taxonomy", func(product *ProductImportProduct, _ *productImportSnapshot) { product.Publications[0].CategoryID = 99 }},
		{"inactive_taxonomy", "inactive_taxonomy", func(product *ProductImportProduct, _ *productImportSnapshot) {
			product.Publications[0].CategoryID, product.Publications[0].SubcategoryID = 30, 31
		}},
		{"legacy_unit", "invalid_value", func(product *ProductImportProduct, _ *productImportSnapshot) { product.Unit = "G" }},
		{"zero_price", "invalid_value", func(product *ProductImportProduct, _ *productImportSnapshot) { product.Publications[0].PriceCents = 0 }},
		{"missing_name", "invalid_value", func(product *ProductImportProduct, _ *productImportSnapshot) { product.Name = "" }},
		{"kg_without_weight", "invalid_value", func(product *ProductImportProduct, _ *productImportSnapshot) { product.Unit = "KG" }},
		{"package_pair", "invalid_value", func(product *ProductImportProduct, _ *productImportSnapshot) {
			product.UnitContentValue = stringPointer("500")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			product := productImportV2Create("create-1", catalogaudience.Individual)
			snapshot := productImportV2Snapshot()
			test.mutate(&product, &snapshot)
			plan := buildProductImportPlan(ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{product}}, snapshot)
			if plan.Valid || !containsImportError(plan.Errors, test.code) {
				t.Fatalf("règle Create %s absente: %+v", test.name, plan)
			}
		})
	}

	kg := productImportV2Create("kg-1", catalogaudience.Individual)
	kg.Unit = "KG"
	kg.WeightKg = stringPointer("1.500")
	value, unit := "500", "G"
	kg.UnitContentValue, kg.UnitContentUnit = &value, &unit
	plan := buildProductImportPlan(ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{kg}}, productImportV2Snapshot())
	if !plan.Valid || plan.Summary.Created != 1 {
		t.Fatalf("KG/PACKAGE_V2 valide refusé: %+v", plan)
	}
}

func TestBuildProductImportPlanV2MixedSummaryAndOrder(t *testing.T) {
	snapshot := productImportV2Snapshot()
	updates := make([]ProductImportProduct, 8)
	for index := range updates {
		id := int64(index + 1)
		reference := "P" + formatIndex(index+1)
		version := time.Date(2026, 9, 21, 10, index, 0, 0, time.UTC)
		publication := ProductImportPublication{Audience: catalogaudience.Individual, CategoryID: 10, SubcategoryID: 11, PriceCents: 500, Active: true}
		updates[index] = ProductImportProduct{
			Operation: productImportOperationUpdate, ID: id, Reference: reference, ExpectedUpdatedAt: version,
			Name: "Produit", Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "0", Publications: []ProductImportPublication{publication},
			identity: productImportIdentityPresence{ID: true, IDValid: true, Reference: true, ExpectedUpdatedAt: true, ExpectedUpdatedAtValid: true},
		}
		snapshot.Products[id] = productImportCurrent{
			ID: id, Reference: reference, UpdatedAt: version, Name: "Produit", Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "0",
			Publications: map[catalogaudience.Audience]ProductImportPublication{catalogaudience.Individual: publication},
		}
		if index < 3 {
			updates[index].Name = "Produit modifié " + formatIndex(index)
		}
	}
	document := ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{
		productImportV2Create("create-a", catalogaudience.Individual), updates[0], productImportV2Create("create-b", catalogaudience.Company),
	}}
	document.Products = append(document.Products, updates[1:]...)
	plan := buildProductImportPlan(document, snapshot)
	if !plan.Valid || plan.Summary != (ProductImportSummary{Total: 10, Created: 2, Updated: 3, Unchanged: 5}) || len(plan.Operations) != 5 {
		t.Fatalf("résumé mixte V2 incorrect: %+v", plan)
	}
	wantOperations := []string{"create", "update", "create", "update", "update"}
	for index, want := range wantOperations {
		if plan.Operations[index].Operation != want {
			t.Fatalf("ordre opérations incorrect: %+v", plan.Operations)
		}
	}
}

func TestBuildProductImportPlanV2UpdateIdentityRules(t *testing.T) {
	base := ProductImportProduct{Operation: productImportOperationUpdate, ID: 1, Reference: "P1", ExpectedUpdatedAt: time.Now().UTC(), identity: productImportIdentityPresence{ID: true, IDValid: true, Reference: true, ExpectedUpdatedAt: true, ExpectedUpdatedAtValid: true}}
	for _, test := range []struct {
		name, code string
		mutate     func(*ProductImportProduct)
	}{
		{"import_id", "forbidden_update_field", func(product *ProductImportProduct) { product.identity.ImportID = true }},
		{"missing_id", "invalid_product_id", func(product *ProductImportProduct) { product.identity.ID = false }},
		{"missing_reference", "invalid_reference", func(product *ProductImportProduct) { product.identity.Reference = false }},
		{"missing_version", "invalid_expected_updated_at", func(product *ProductImportProduct) { product.identity.ExpectedUpdatedAt = false }},
	} {
		t.Run(test.name, func(t *testing.T) {
			product := base
			test.mutate(&product)
			plan := buildProductImportPlan(ProductImportDocument{SchemaVersion: 2, Products: []ProductImportProduct{product}}, productImportV2Snapshot())
			if plan.Valid || !containsImportError(plan.Errors, test.code) {
				t.Fatalf("identité Update %s non refusée: %+v", test.name, plan)
			}
		})
	}
}

func TestBuildProductImportPlanV2LimitsStructuredErrors(t *testing.T) {
	products := make([]ProductImportProduct, maxProductImportErrors+10)
	for index := range products {
		products[index] = ProductImportProduct{Operation: "delete"}
	}
	plan := buildProductImportPlan(ProductImportDocument{SchemaVersion: 2, Products: products}, productImportV2Snapshot())
	if plan.Valid || len(plan.Errors) != maxProductImportErrors || !plan.ErrorsTruncated {
		t.Fatalf("limite d'erreurs V2 incorrecte: errors=%d truncated=%t", len(plan.Errors), plan.ErrorsTruncated)
	}
}

func countImportErrors(errors []ProductImportError, code string) int {
	count := 0
	for _, item := range errors {
		if item.Code == code {
			count++
		}
	}
	return count
}

func hasImportErrorAt(errors []ProductImportError, path, code string) bool {
	for _, item := range errors {
		if item.Path == path && item.Code == code {
			return true
		}
	}
	return false
}
