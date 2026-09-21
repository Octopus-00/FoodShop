package products

import (
	"context"
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"

	"foodshop/api/internal/catalogaudience"
)

const maxProductImportErrors = 100

type ProductImportDocument struct {
	SchemaVersion int
	ExportedAt    time.Time
	ProductCount  int
	Products      []ProductImportProduct
}

type ProductImportProduct struct {
	ID                int64
	Reference         string
	ExpectedUpdatedAt time.Time
	Name              string
	Detail            *string
	Unit              string
	UnitQuantity      *string
	UnitContentValue  *string
	UnitContentUnit   *string
	WeightKg          *string
	Origin            *string
	TaxCategoryID     int64
	MinimumStock      string
	Publications      []ProductImportPublication
}

type ProductImportPublication struct {
	Audience      catalogaudience.Audience
	CategoryID    int64
	SubcategoryID int64
	PriceCents    int32
	Active        bool
}

type ProductImportSummary struct {
	Total     int `json:"total"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
}

type ProductImportChange struct {
	ID        string   `json:"id"`
	Reference string   `json:"reference"`
	Fields    []string `json:"fields"`
}

type ProductImportError struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ProductImportPlan struct {
	Valid           bool                  `json:"valid"`
	Summary         ProductImportSummary  `json:"summary"`
	Changes         []ProductImportChange `json:"changes"`
	Errors          []ProductImportError  `json:"errors"`
	ErrorsTruncated bool                  `json:"errors_truncated"`
	HasStale        bool                  `json:"-"`
}

type productImportPublicationKey struct {
	ProductID int64
	Audience  catalogaudience.Audience
}

type productImportTaxonomyKey struct {
	Audience      catalogaudience.Audience
	CategoryID    int64
	SubcategoryID int64
}

type productImportCurrent struct {
	ID               int64
	Reference        string
	UpdatedAt        time.Time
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
	Publications     map[catalogaudience.Audience]ProductImportPublication
}

type productImportSnapshot struct {
	Products        map[int64]productImportCurrent
	TaxCategories   map[int64]bool
	Taxonomy        map[productImportTaxonomyKey]bool
	PromotionPrices map[productImportPublicationKey]int32
}

type productImportRepository interface {
	LoadProductImportSnapshot(context.Context, []int64) (productImportSnapshot, error)
}

func (s *Service) ValidateProductImport(ctx context.Context, document ProductImportDocument) (ProductImportPlan, error) {
	repository, ok := s.repository.(productImportRepository)
	if !ok {
		return ProductImportPlan{}, serviceError("validate product import dependencies", errors.New("product import repository unavailable"))
	}
	ids := make([]int64, 0, len(document.Products))
	for _, product := range document.Products {
		ids = append(ids, product.ID)
	}
	snapshot, err := repository.LoadProductImportSnapshot(ctx, ids)
	if err != nil {
		return ProductImportPlan{}, serviceError("validate product import snapshot", err)
	}
	return buildProductImportPlan(document, snapshot), nil
}

type importErrorCollector struct {
	errors    []ProductImportError
	truncated bool
	hasStale  bool
}

func (c *importErrorCollector) add(path, code, message string) {
	if code == "stale_product" {
		c.hasStale = true
	}
	if len(c.errors) >= maxProductImportErrors {
		c.truncated = true
		return
	}
	c.errors = append(c.errors, ProductImportError{Path: path, Code: code, Message: message})
}

func buildProductImportPlan(document ProductImportDocument, snapshot productImportSnapshot) ProductImportPlan {
	plan := ProductImportPlan{Summary: ProductImportSummary{Total: len(document.Products)}, Changes: []ProductImportChange{}, Errors: []ProductImportError{}}
	collector := &importErrorCollector{errors: []ProductImportError{}}
	seenIDs, seenReferences := make(map[int64]int), make(map[string]int)
	for index, desired := range document.Products {
		base := importProductPath(index)
		if previous, duplicate := seenIDs[desired.ID]; duplicate {
			collector.add(base+".id", "duplicate_product_id", "Identifiant produit dupliqué dans le document.")
			collector.add(importProductPath(previous)+".id", "duplicate_product_id", "Identifiant produit dupliqué dans le document.")
			continue
		}
		seenIDs[desired.ID] = index
		if previous, duplicate := seenReferences[desired.Reference]; duplicate {
			collector.add(base+".reference", "duplicate_reference", "Référence produit dupliquée dans le document.")
			collector.add(importProductPath(previous)+".reference", "duplicate_reference", "Référence produit dupliquée dans le document.")
			continue
		}
		seenReferences[desired.Reference] = index
		current, exists := snapshot.Products[desired.ID]
		if !exists {
			collector.add(base+".id", "unknown_product", "Produit inconnu.")
			continue
		}
		if desired.Reference != current.Reference {
			collector.add(base+".reference", "reference_mismatch", "L'identifiant et la référence ne désignent pas le même produit.")
			continue
		}
		fields, valid := compareImportedProduct(base, desired, current, snapshot, collector)
		if !valid {
			continue
		}
		if len(fields) == 0 {
			plan.Summary.Unchanged++
			continue
		}
		plan.Summary.Updated++
		plan.Changes = append(plan.Changes, ProductImportChange{ID: formatProductID(desired.ID), Reference: desired.Reference, Fields: fields})
		if !desired.ExpectedUpdatedAt.Equal(current.UpdatedAt) {
			collector.add(base+".expected_updated_at", "stale_product", "Le produit a été modifié entre-temps.")
		}
	}
	plan.Errors, plan.ErrorsTruncated, plan.HasStale = collector.errors, collector.truncated, collector.hasStale
	plan.Valid = len(plan.Errors) == 0
	sortImportPlan(&plan)
	return plan
}

func compareImportedProduct(base string, desired ProductImportProduct, current productImportCurrent, snapshot productImportSnapshot, collector *importErrorCollector) ([]string, bool) {
	seenAudience := make(map[catalogaudience.Audience]struct{})
	for index, publication := range desired.Publications {
		path := base + ".publications[" + formatIndex(index) + "]"
		if !catalogaudience.Valid(publication.Audience) {
			collector.add(path+".customer_type", "invalid_customer_type", "Type de clientèle invalide.")
			continue
		}
		if _, duplicate := seenAudience[publication.Audience]; duplicate {
			collector.add(path+".customer_type", "duplicate_audience", "Audience dupliquée pour ce produit.")
		}
		seenAudience[publication.Audience] = struct{}{}
	}
	if len(seenAudience) != len(desired.Publications) {
		return nil, false
	}

	// Une unité historique non vendable ne peut traverser le moteur de mutation
	// que lors d'un round-trip strictement identique.
	if !validProductUnit(strings.Trim(desired.Unit, " ")) {
		if importedProductSemanticallyEqual(desired, current) {
			return nil, true
		}
		collector.add(base+".unit", "invalid_unit", "L'unité historique ne peut pas être modifiée.")
		return nil, false
	}

	publications := desired.Publications
	if len(publications) == 0 {
		publications = []ProductImportPublication{{Audience: catalogaudience.Individual, CategoryID: 1, SubcategoryID: 1, PriceCents: 1}}
	}
	var normalized UpdateParams
	for index, publication := range publications {
		candidate, err := normalizeProductMutation(productMutationFromFields(publication.Audience, desired.Name, desired.Detail,
			publication.CategoryID, publication.SubcategoryID, publication.PriceCents, desired.Unit, desired.UnitQuantity,
			desired.UnitContentValue, desired.UnitContentUnit, desired.WeightKg, desired.Origin, desired.TaxCategoryID,
			desired.MinimumStock, publication.Active))
		if err != nil {
			publicationPath := ""
			if len(desired.Publications) > 0 {
				publicationPath = base + ".publications[" + formatIndex(index) + "]"
			}
			addMutationValidationError(collector, base, publicationPath, err)
			return nil, false
		}
		normalized = candidate
	}

	valid := true
	if normalized.TaxCategoryID != current.TaxCategoryID {
		active, exists := snapshot.TaxCategories[normalized.TaxCategoryID]
		if !exists {
			collector.add(base+".tax_category_id", "unknown_tax_category", "Catégorie de taxe inconnue.")
			valid = false
		} else if !active {
			collector.add(base+".tax_category_id", "inactive_tax_category", "La nouvelle catégorie de taxe doit être active.")
			valid = false
		}
	}

	publicationFields := make([]string, 0)
	for _, publication := range desired.Publications {
		currentPublication, exists := current.Publications[publication.Audience]
		prefix := "publications[" + string(publication.Audience) + "]"
		if !exists {
			collector.add(base+"."+prefix, "unknown_publication", "La publication n'existe pas pour ce produit.")
			valid = false
			continue
		}
		if publication.CategoryID != currentPublication.CategoryID || publication.SubcategoryID != currentPublication.SubcategoryID {
			active, exists := snapshot.Taxonomy[productImportTaxonomyKey{Audience: publication.Audience, CategoryID: publication.CategoryID, SubcategoryID: publication.SubcategoryID}]
			if !exists {
				collector.add(base+"."+prefix, "unknown_taxonomy", "Paire catégorie/sous-catégorie inconnue.")
				valid = false
			} else if !active {
				collector.add(base+"."+prefix, "inactive_taxonomy", "La nouvelle paire catégorie/sous-catégorie doit être active.")
				valid = false
			}
		}
		if publication.PriceCents != currentPublication.PriceCents {
			if promotion, exists := snapshot.PromotionPrices[productImportPublicationKey{ProductID: desired.ID, Audience: publication.Audience}]; exists && publication.PriceCents <= promotion {
				collector.add(base+"."+prefix+".price_cents", "promotion_price_conflict", "Le prix normal doit rester supérieur au prix promotionnel.")
				valid = false
			}
		}
		if publication.CategoryID != currentPublication.CategoryID {
			publicationFields = append(publicationFields, prefix+".category_id")
		}
		if publication.SubcategoryID != currentPublication.SubcategoryID {
			publicationFields = append(publicationFields, prefix+".subcategory_id")
		}
		if publication.PriceCents != currentPublication.PriceCents {
			publicationFields = append(publicationFields, prefix+".price_cents")
		}
		if publication.Active != currentPublication.Active {
			publicationFields = append(publicationFields, prefix+".active")
		}
	}
	if !valid {
		return nil, false
	}
	fields := compareImportedCore(normalized, current)
	fields = append(fields, publicationFields...)
	return fields, true
}

func compareImportedCore(desired UpdateParams, current productImportCurrent) []string {
	fields := make([]string, 0)
	if desired.Name != current.Name {
		fields = append(fields, "name")
	}
	if !optionalStringEqual(desired.Detail, current.Detail) {
		fields = append(fields, "detail")
	}
	if desired.Unit != current.Unit {
		fields = append(fields, "unit")
	}
	if !optionalDecimalEqual(desired.UnitQuantity, current.UnitQuantity) {
		fields = append(fields, "unit_quantity")
	}
	if !optionalDecimalEqual(desired.UnitContentValue, current.UnitContentValue) {
		fields = append(fields, "unit_content_value")
	}
	if !optionalStringEqual(desired.UnitContentUnit, current.UnitContentUnit) {
		fields = append(fields, "unit_content_unit")
	}
	if !optionalDecimalEqual(desired.WeightKg, current.WeightKg) {
		fields = append(fields, "weight_kg")
	}
	if !optionalStringEqual(desired.Origin, current.Origin) {
		fields = append(fields, "origin")
	}
	if desired.TaxCategoryID != current.TaxCategoryID {
		fields = append(fields, "tax_category_id")
	}
	if !decimalEqual(desired.MinimumStock, current.MinimumStock) {
		fields = append(fields, "minimum_stock")
	}
	return fields
}

func importedProductSemanticallyEqual(desired ProductImportProduct, current productImportCurrent) bool {
	if strings.Trim(desired.Name, " ") != current.Name || strings.Trim(desired.Unit, " ") != current.Unit || desired.TaxCategoryID != current.TaxCategoryID ||
		!optionalTrimmedEqual(desired.Detail, current.Detail) || !optionalDecimalEqual(desired.UnitQuantity, current.UnitQuantity) ||
		!optionalDecimalEqual(desired.UnitContentValue, current.UnitContentValue) || !optionalTrimmedEqual(desired.UnitContentUnit, current.UnitContentUnit) ||
		!optionalDecimalEqual(desired.WeightKg, current.WeightKg) || !optionalTrimmedEqual(desired.Origin, current.Origin) || !decimalEqual(desired.MinimumStock, current.MinimumStock) {
		return false
	}
	for _, publication := range desired.Publications {
		currentPublication, exists := current.Publications[publication.Audience]
		if !exists || publication.CategoryID != currentPublication.CategoryID || publication.SubcategoryID != currentPublication.SubcategoryID ||
			publication.PriceCents != currentPublication.PriceCents || publication.Active != currentPublication.Active {
			return false
		}
	}
	return true
}

func addMutationValidationError(collector *importErrorCollector, productPath, publicationPath string, err error) {
	var validation ValidationError
	if errors.As(err, &validation) {
		path := productPath
		switch validation.Field {
		case "customer_type", "category_id", "subcategory_id", "price_cents", "active":
			if publicationPath != "" {
				path = publicationPath
			}
		}
		collector.add(path+"."+validation.Field, "invalid_value", "Valeur produit invalide.")
		return
	}
	collector.add(productPath, "invalid_product", "Produit invalide.")
}

func optionalTrimmedEqual(left, right *string) bool {
	normalize := func(value *string) *string {
		if value == nil {
			return nil
		}
		trimmed := strings.Trim(*value, " ")
		if trimmed == "" {
			return nil
		}
		return &trimmed
	}
	return optionalStringEqual(normalize(left), normalize(right))
}

func optionalStringEqual(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func optionalDecimalEqual(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return decimalEqual(*left, *right)
}

func decimalEqual(left, right string) bool {
	a, okA := new(big.Rat).SetString(strings.Trim(left, " "))
	b, okB := new(big.Rat).SetString(strings.Trim(right, " "))
	return okA && okB && a.Cmp(b) == 0
}

func importProductPath(index int) string { return "products[" + formatIndex(index) + "]" }
func formatIndex(value int) string       { return new(big.Int).SetInt64(int64(value)).String() }
func formatProductID(value int64) string { return new(big.Int).SetInt64(value).String() }

func sortImportPlan(plan *ProductImportPlan) {
	for i := range plan.Changes {
		sort.Strings(plan.Changes[i].Fields)
	}
}
