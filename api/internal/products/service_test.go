package products_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/products"
	"foodshop/api/internal/subcategories"
)

type productRepoDouble struct {
	createIn                                                             products.CreateParams
	updateIn                                                             products.UpdateParams
	adminUpdateIn                                                        products.AdminUpdateParams
	activeIn                                                             bool
	activeVersion                                                        time.Time
	listIn                                                               products.ListParams
	id                                                                   int64
	createOut, getOut, updateOut                                         products.AdminProduct
	listOut                                                              products.ListResult
	taxOut                                                               products.TaxCategory
	adminListOut                                                         products.AdminProductPage
	adminTaxonomyOut                                                     products.AdminTaxonomy
	exportOut                                                            []products.ExportProduct
	createErr, getErr, listErr, updateErr, deleteErr, taxErr             error
	adminListErr, adminTaxonomyErr                                       error
	exportErr                                                            error
	createCalls, getCalls, listCalls, updateCalls, deleteCalls, taxCalls int
	adminListCalls, adminTaxonomyCalls                                   int
	exportCalls                                                          int
	adminListIn                                                          products.AdminListInput
}

func (r *productRepoDouble) Create(_ context.Context, p products.CreateParams) (products.AdminProduct, error) {
	r.createCalls++
	r.createIn = p
	return r.createOut, r.createErr
}
func (r *productRepoDouble) CreateAdmin(ctx context.Context, p products.CreateParams) (products.AdminProduct, error) {
	return r.Create(ctx, p)
}
func (r *productRepoDouble) CreateAdminForAudience(ctx context.Context, _ catalogaudience.Audience, p products.CreateParams) (products.AdminProduct, error) {
	return r.Create(ctx, p)
}
func (r *productRepoDouble) GetAdminForAudience(ctx context.Context, _ catalogaudience.Audience, id int64) (products.AdminProduct, error) {
	return r.GetByID(ctx, id)
}
func (r *productRepoDouble) UpdateAdminForAudience(_ context.Context, _ catalogaudience.Audience, id int64, p products.AdminUpdateParams) (products.AdminProduct, error) {
	r.updateCalls++
	r.id, r.adminUpdateIn = id, p
	return r.updateOut, r.updateErr
}
func (r *productRepoDouble) SetAdminActiveForAudience(_ context.Context, _ catalogaudience.Audience, id int64, active bool, version time.Time) (products.AdminActiveResult, error) {
	return r.SetAdminActive(context.Background(), id, active, version)
}
func (r *productRepoDouble) ListUnpublished(context.Context, catalogaudience.Audience, string) ([]products.UnpublishedProduct, error) {
	return nil, nil
}
func (r *productRepoDouble) PublishExisting(context.Context, catalogaudience.Audience, int64, products.PublishExistingInput) (products.AdminProduct, error) {
	return products.AdminProduct{}, nil
}
func (r *productRepoDouble) ListAdminTaxCategories(context.Context) ([]products.TaxCategory, error) {
	return []products.TaxCategory{}, nil
}
func (r *productRepoDouble) GetByID(_ context.Context, id int64) (products.AdminProduct, error) {
	r.getCalls++
	r.id = id
	return r.getOut, r.getErr
}
func (r *productRepoDouble) List(_ context.Context, p products.ListParams) (products.ListResult, error) {
	r.listCalls++
	r.listIn = p
	return r.listOut, r.listErr
}
func (r *productRepoDouble) Update(_ context.Context, id int64, p products.UpdateParams) (products.AdminProduct, error) {
	r.updateCalls++
	r.id = id
	r.updateIn = p
	return r.updateOut, r.updateErr
}
func (r *productRepoDouble) UpdateAdmin(_ context.Context, id int64, p products.AdminUpdateParams) (products.AdminProduct, error) {
	r.updateCalls++
	r.id, r.adminUpdateIn = id, p
	return r.updateOut, r.updateErr
}
func (r *productRepoDouble) SetAdminActive(_ context.Context, id int64, active bool, version time.Time) (products.AdminActiveResult, error) {
	r.updateCalls++
	r.id, r.activeIn, r.activeVersion = id, active, version
	return products.AdminActiveResult{ID: id, Active: active, UpdatedAt: version.Add(time.Second)}, r.updateErr
}
func (r *productRepoDouble) Delete(_ context.Context, id int64) error {
	r.deleteCalls++
	r.id = id
	return r.deleteErr
}
func (r *productRepoDouble) GetTaxCategoryByID(_ context.Context, id int64) (products.TaxCategory, error) {
	r.taxCalls++
	r.id = id
	return r.taxOut, r.taxErr
}

func (r *productRepoDouble) ExportProducts(context.Context) ([]products.ExportProduct, error) {
	r.exportCalls++
	return r.exportOut, r.exportErr
}
func (r *productRepoDouble) ListAdmin(_ context.Context, input products.AdminListInput, _ time.Time) (products.AdminProductPage, error) {
	r.adminListCalls++
	r.adminListIn = input
	return r.adminListOut, r.adminListErr
}
func (r *productRepoDouble) ListAdminTaxonomy(context.Context) (products.AdminTaxonomy, error) {
	r.adminTaxonomyCalls++
	return r.adminTaxonomyOut, r.adminTaxonomyErr
}

// La suite vérifie la composition des invariants Product sans persistance réelle : normalisation,
// taxonomie, audience et relations legacy doivent être validées avant l'appel repository.
func TestUpdateAdminPreservesStateAndLegacyRelations(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	repo := &productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 7, Active: false, CategoryID: 1, SubcategoryID: 2, TaxCategoryID: 3, UpdatedAt: now}}, updateOut: products.AdminProduct{Product: products.Product{ID: 7}}}
	s := products.NewProductService(repo, categoryReader{}, subcategoryReader{})
	_, err := s.UpdateAdminProduct(context.Background(), 7, products.AdminUpdateInput{Name: "Nom", CategoryID: 1, SubcategoryID: 2, PriceCents: 450, Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "0.000", ExpectedUpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	if repo.adminUpdateIn.Active || !repo.adminUpdateIn.ExpectedUpdatedAt.Equal(now) {
		t.Fatal("normalisation ou conservation active incorrecte")
	}
}

func TestSetAdminProductActiveDelegatesExactVersion(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	repo := &productRepoDouble{}
	s := products.NewProductService(repo, categoryReader{}, subcategoryReader{})
	result, err := s.SetAdminProductActive(context.Background(), 7, false, now)
	if err != nil || result.Active || repo.id != 7 || repo.activeIn || !repo.activeVersion.Equal(now) {
		t.Fatal("activation Admin mal déléguée")
	}
}

type categoryReader struct {
	values []categories.Category
	err    error
}

func (r categoryReader) List(context.Context, catalogaudience.Audience) ([]categories.Category, error) {
	return r.values, r.err
}

type subcategoryReader struct {
	values []subcategories.Subcategory
	err    error
}

func (r subcategoryReader) List(context.Context, catalogaudience.Audience) ([]subcategories.Subcategory, error) {
	return r.values, r.err
}

func validCreate() products.CreateInput {
	return products.CreateInput{Reference: " REF-001 ", Name: " Product ", CategoryID: 1, SubcategoryID: 2,
		PriceCents: 1, Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "0.000", InitialStock: "0", Active: true}
}
func validUpdate() products.UpdateInput {
	return products.UpdateInput{Name: " Product ", CategoryID: 1, SubcategoryID: 2, PriceCents: 1,
		Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "0", Active: true}
}
func service(repo *productRepoDouble) *products.Service {
	return products.NewProductService(repo, categoryReader{values: []categories.Category{{ID: 1}}}, subcategoryReader{values: []subcategories.Subcategory{{ID: 2, CategoryID: 1}}})
}

func TestServiceListAdminDefaultsAndValidation(t *testing.T) {
	repository := &productRepoDouble{adminListOut: products.AdminProductPage{Total: 3}}
	result, err := service(repository).ListAdmin(context.Background(), products.AdminListInput{Search: "  été  "}, time.Now())
	if err != nil || result.Total != 3 || repository.adminListCalls != 1 || repository.adminListIn.Page != 1 || repository.adminListIn.Limit != 40 || repository.adminListIn.Search != "été" {
		t.Fatalf("normalisation Admin incorrecte: input=%+v result=%+v err=%v", repository.adminListIn, result, err)
	}
	for _, input := range []products.AdminListInput{{Page: -1}, {Limit: 101}, {Search: strings.Repeat("é", 101)}} {
		before := repository.adminListCalls
		if _, err := service(repository).ListAdmin(context.Background(), input, time.Now()); err == nil || repository.adminListCalls != before {
			t.Fatal("entrée Admin invalide transmise au repository")
		}
	}
}

func TestServiceCreateAdminRequiresActiveTaxonomy(t *testing.T) {
	input := validCreate()
	input.InitialStock = ""
	for _, test := range []struct {
		name              string
		categoryActive    bool
		subcategoryActive bool
		taxActive         bool
		wantError         error
	}{
		{"valid", true, true, true, nil},
		{"inactive_category", false, true, true, products.ErrValidation},
		{"inactive_subcategory", true, false, true, products.ErrValidation},
		{"inactive_tax", true, true, false, products.ErrTaxCategoryInactive},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &productRepoDouble{taxOut: products.TaxCategory{ID: 3, Active: test.taxActive}, createOut: product()}
			service := products.NewProductService(repository,
				categoryReader{values: []categories.Category{{ID: 1, Active: test.categoryActive}}},
				subcategoryReader{values: []subcategories.Subcategory{{ID: 2, CategoryID: 1, Active: test.subcategoryActive}}})
			_, err := service.CreateAdminProduct(context.Background(), input)
			if !errors.Is(err, test.wantError) || (test.wantError == nil && repository.createCalls != 1) || (test.wantError != nil && repository.createCalls != 0) {
				t.Fatalf("résultat création Admin incorrect: err=%v calls=%d", err, repository.createCalls)
			}
		})
	}
}

func TestServiceCreateAdminForAudienceLeavesReferenceToRepository(t *testing.T) {
	input := validCreate()
	input.Reference = "CLIENT-MUST-NOT-CHOOSE"
	repository := &productRepoDouble{
		taxOut:    products.TaxCategory{ID: 3, Active: true},
		createOut: products.AdminProduct{Product: products.Product{Reference: "P000123"}},
	}
	service := products.NewProductService(repository,
		categoryReader{values: []categories.Category{{ID: 1, Active: true}}},
		subcategoryReader{values: []subcategories.Subcategory{{ID: 2, CategoryID: 1, Active: true}}})
	created, err := service.CreateAdminProductForAudience(context.Background(), catalogaudience.Individual, input)
	if err != nil || created.Reference != "P000123" || repository.createCalls != 1 || repository.createIn.Reference != "" || repository.createIn.InitialStock != "0" {
		t.Fatalf("création automatique incorrecte: created=%+v params=%+v calls=%d err=%v", created, repository.createIn, repository.createCalls, err)
	}
}

func TestServiceAdminProductWriteContract(t *testing.T) {
	weight := "1.500"
	contentValue, contentUnit := "1.000", "L"
	for _, unit := range []string{"PIECE", "COLIS", "BOUTEILLE", "KG"} {
		t.Run("create_"+unit, func(t *testing.T) {
			input := validCreate()
			input.Unit, input.PriceCents = unit, 3500
			if unit == "KG" || unit == "COLIS" {
				input.WeightKg = &weight
			}
			if unit == "BOUTEILLE" {
				input.UnitContentValue, input.UnitContentUnit = &contentValue, &contentUnit
			}
			repository := &productRepoDouble{taxOut: products.TaxCategory{ID: 3, Active: true}, createOut: product()}
			productService := products.NewProductService(repository,
				categoryReader{values: []categories.Category{{ID: 1, Active: true}}},
				subcategoryReader{values: []subcategories.Subcategory{{ID: 2, CategoryID: 1, Active: true}}})
			if _, err := productService.CreateAdminProductForAudience(context.Background(), catalogaudience.Individual, input); err != nil || repository.createCalls != 1 {
				t.Fatalf("unité vendable %s refusée: err=%v calls=%d", unit, err, repository.createCalls)
			}
			if unit == "KG" && (repository.createIn.WeightKg == nil || *repository.createIn.WeightKg != "1.500" || repository.createIn.PriceCents != 3500) {
				t.Fatalf("contrat Ail KG altéré: %+v", repository.createIn)
			}
		})
	}

	for _, unit := range []string{"G", "L", "ML"} {
		t.Run("reject_create_"+unit, func(t *testing.T) {
			input := validCreate()
			input.Unit = unit
			repository := &productRepoDouble{}
			_, err := service(repository).CreateAdminProductForAudience(context.Background(), catalogaudience.Individual, input)
			if !errors.Is(err, products.ErrValidation) || repository.createCalls != 0 || repository.taxCalls != 0 {
				t.Fatalf("unité historique %s acceptée ou écrite: err=%v create=%d tax=%d", unit, err, repository.createCalls, repository.taxCalls)
			}
		})
	}

	for _, test := range []struct {
		name   string
		weight *string
	}{
		{"missing", nil},
		{"zero", productStringPointer("0")},
		{"negative", productStringPointer("-1")},
	} {
		t.Run("reject_kg_weight_"+test.name, func(t *testing.T) {
			input := validCreate()
			input.Unit, input.WeightKg = "KG", test.weight
			repository := &productRepoDouble{}
			_, err := service(repository).CreateAdminProductForAudience(context.Background(), catalogaudience.Individual, input)
			if !errors.Is(err, products.ErrValidation) || repository.createCalls != 0 || repository.taxCalls != 0 {
				t.Fatalf("poids KG invalide accepté ou écrit: err=%v create=%d tax=%d", err, repository.createCalls, repository.taxCalls)
			}
		})
	}
}

func TestServiceAdminProductUpdateContract(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	weight := "0.750"
	validInput := func(unit string, weight *string) products.AdminUpdateInput {
		return products.AdminUpdateInput{Name: "Nom", CategoryID: 1, SubcategoryID: 2, PriceCents: 3500,
			Unit: unit, WeightKg: weight, TaxCategoryID: 3, MinimumStock: "0", ExpectedUpdatedAt: now}
	}
	newRepository := func() *productRepoDouble {
		return &productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 7, CategoryID: 1, SubcategoryID: 2, TaxCategoryID: 3, Active: true, UpdatedAt: now}}, updateOut: product()}
	}
	for _, unit := range []string{"PIECE", "COLIS", "BOUTEILLE", "KG"} {
		t.Run("update_"+unit, func(t *testing.T) {
			repository := newRepository()
			var value *string
			if unit == "KG" {
				value = &weight
			}
			if _, err := service(repository).UpdateAdminProductForAudience(context.Background(), catalogaudience.Individual, 7, validInput(unit, value)); err != nil || repository.updateCalls != 1 {
				t.Fatalf("update %s refusé: err=%v calls=%d", unit, err, repository.updateCalls)
			}
		})
	}
	for _, unit := range []string{"G", "L", "ML"} {
		t.Run("reject_update_"+unit, func(t *testing.T) {
			repository := newRepository()
			_, err := service(repository).UpdateAdminProductForAudience(context.Background(), catalogaudience.Individual, 7, validInput(unit, nil))
			if !errors.Is(err, products.ErrValidation) || repository.updateCalls != 0 {
				t.Fatalf("update historique %s accepté ou écrit: err=%v calls=%d", unit, err, repository.updateCalls)
			}
		})
	}
	for _, test := range []struct {
		name   string
		weight *string
	}{{"missing", nil}, {"zero", productStringPointer("0")}, {"negative", productStringPointer("-1")}} {
		t.Run("reject_update_kg_weight_"+test.name, func(t *testing.T) {
			repository := newRepository()
			_, err := service(repository).UpdateAdminProductForAudience(context.Background(), catalogaudience.Individual, 7, validInput("KG", test.weight))
			if !errors.Is(err, products.ErrValidation) || repository.updateCalls != 0 {
				t.Fatalf("update KG invalide accepté ou écrit: err=%v calls=%d", err, repository.updateCalls)
			}
		})
	}
}

func productStringPointer(value string) *string { return &value }

func TestServiceCreateNormalizes(t *testing.T) {
	detail, origin, quantity, content, contentUnit, weight := "  detail  ", "  Suisse  ", "24.000", "330", " ML ", "0.001"
	in := validCreate()
	in.Detail = &detail
	in.Origin = &origin
	in.UnitQuantity = &quantity
	in.UnitContentValue = &content
	in.UnitContentUnit = &contentUnit
	in.WeightKg = &weight
	repo := &productRepoDouble{taxOut: products.TaxCategory{ID: 3, Active: true}, createOut: products.AdminProduct{Product: products.Product{Reference: "REF-001"}}}
	got, err := service(repo).Create(context.Background(), in)
	if err != nil || got.Reference != "REF-001" || repo.createIn.Reference != "REF-001" || repo.createIn.Name != "Product" || *repo.createIn.Detail != "detail" || *repo.createIn.Origin != "Suisse" || *repo.createIn.UnitContentUnit != "ML" {
		t.Fatal("normalisation Create incorrecte")
	}
	if _, present := reflect.TypeOf(repo.createIn).FieldByName("ImagePath"); present || repo.createCalls != 1 {
		t.Fatal("champ image ou appel Create inattendu")
	}
}

func TestServiceCreateOptionalEmptyBecomesNil(t *testing.T) {
	empty := "   "
	in := validCreate()
	in.Detail = &empty
	in.Origin = &empty
	repo := &productRepoDouble{taxOut: products.TaxCategory{Active: true}}
	_, err := service(repo).Create(context.Background(), in)
	if err != nil || repo.createIn.Detail != nil || repo.createIn.Origin != nil {
		t.Fatal("option vide non convertie en nil")
	}
}

func TestServiceCreateValidation(t *testing.T) {
	long51 := strings.Repeat("é", 51)
	long256 := strings.Repeat("é", 256)
	long101 := strings.Repeat("é", 101)
	invalid := string([]byte{0xff})
	zero, positive, negative, bad, nan, inf, sci, tooLarge, scale := "0", "1", "-0.001", "abc", "NaN", "Inf", "1e3", "1234567890", "1.0001"
	tests := []struct {
		name   string
		mutate func(*products.CreateInput)
	}{
		{"reference_empty", func(p *products.CreateInput) { p.Reference = "   " }}, {"reference_long", func(p *products.CreateInput) { p.Reference = long51 }}, {"reference_utf8", func(p *products.CreateInput) { p.Reference = invalid }},
		{"name_empty", func(p *products.CreateInput) { p.Name = "" }}, {"name_long", func(p *products.CreateInput) { p.Name = long256 }}, {"name_utf8", func(p *products.CreateInput) { p.Name = invalid }},
		{"detail_long", func(p *products.CreateInput) { p.Detail = &long256 }}, {"origin_long", func(p *products.CreateInput) { p.Origin = &long101 }},
		{"unit", func(p *products.CreateInput) { p.Unit = "piece" }}, {"price_zero", func(p *products.CreateInput) { p.PriceCents = 0 }}, {"price_negative", func(p *products.CreateInput) { p.PriceCents = -1 }},
		{"weight_zero", func(p *products.CreateInput) { p.WeightKg = &zero }}, {"weight_negative", func(p *products.CreateInput) { p.WeightKg = &negative }},
		{"minimum_negative", func(p *products.CreateInput) { p.MinimumStock = negative }}, {"initial_negative", func(p *products.CreateInput) { p.InitialStock = negative }},
		{"quantity_zero", func(p *products.CreateInput) { p.UnitQuantity = &zero }}, {"quantity_negative", func(p *products.CreateInput) { p.UnitQuantity = &negative }},
		{"content_value_only", func(p *products.CreateInput) { p.UnitContentValue = &positive }}, {"content_unit_only", func(p *products.CreateInput) { u := "ML"; p.UnitContentUnit = &u }},
		{"decimal_bad", func(p *products.CreateInput) { p.MinimumStock = bad }}, {"decimal_nan", func(p *products.CreateInput) { p.MinimumStock = nan }}, {"decimal_inf", func(p *products.CreateInput) { p.MinimumStock = inf }},
		{"decimal_scientific", func(p *products.CreateInput) { p.MinimumStock = sci }}, {"decimal_precision", func(p *products.CreateInput) { p.MinimumStock = tooLarge }}, {"decimal_scale", func(p *products.CreateInput) { p.MinimumStock = scale }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := validCreate()
			tc.mutate(&in)
			repo := &productRepoDouble{taxOut: products.TaxCategory{Active: true}}
			_, err := service(repo).Create(context.Background(), in)
			if !errors.Is(err, products.ErrValidation) || repo.createCalls+repo.taxCalls != 0 {
				t.Fatal("entrée invalide acceptée ou dépendance appelée")
			}
		})
	}
}

func TestServiceDecimalAccepted(t *testing.T) {
	for _, value := range []string{"0", "0.000", "0.001", "1", "1.000", "5.500"} {
		t.Run(value, func(t *testing.T) {
			in := validCreate()
			in.MinimumStock = value
			in.InitialStock = value
			repo := &productRepoDouble{taxOut: products.TaxCategory{Active: true}}
			_, err := service(repo).Create(context.Background(), in)
			if err != nil || repo.createIn.MinimumStock != value {
				t.Fatal("décimal valide refusé")
			}
		})
	}
	positive := "0.001"
	in := validCreate()
	in.WeightKg = &positive
	in.UnitQuantity = &positive
	in.UnitContentValue = &positive
	unit := "ML"
	in.UnitContentUnit = &unit
	if _, err := service(&productRepoDouble{taxOut: products.TaxCategory{Active: true}}).Create(context.Background(), in); err != nil {
		t.Fatal("décimaux optionnels positifs refusés")
	}
}

func TestServiceRelationsAndTax(t *testing.T) {
	base := validCreate()
	for _, tc := range []struct {
		name              string
		cats              []categories.Category
		subs              []subcategories.Subcategory
		tax               products.TaxCategory
		taxErr, errorWant error
	}{
		{"category_absent", nil, []subcategories.Subcategory{{ID: 2, CategoryID: 1}}, products.TaxCategory{}, nil, products.ErrCategoryNotFound},
		{"subcategory_absent", []categories.Category{{ID: 1}}, nil, products.TaxCategory{}, nil, products.ErrSubcategoryNotFound},
		{"mismatch", []categories.Category{{ID: 1}}, []subcategories.Subcategory{{ID: 2, CategoryID: 9}}, products.TaxCategory{}, nil, products.ErrCategorySubcategoryMismatch},
		{"tax_absent", []categories.Category{{ID: 1}}, []subcategories.Subcategory{{ID: 2, CategoryID: 1}}, products.TaxCategory{}, products.ErrTaxCategoryNotFound, products.ErrTaxCategoryNotFound},
		{"tax_inactive", []categories.Category{{ID: 1}}, []subcategories.Subcategory{{ID: 2, CategoryID: 1}}, products.TaxCategory{Active: false}, nil, products.ErrTaxCategoryInactive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &productRepoDouble{taxOut: tc.tax, taxErr: tc.taxErr}
			s := products.NewProductService(repo, categoryReader{values: tc.cats}, subcategoryReader{values: tc.subs})
			_, err := s.Create(context.Background(), base)
			if !errors.Is(err, tc.errorWant) || repo.createCalls != 0 {
				t.Fatal("relation invalide mal classée")
			}
		})
	}
}

func TestServiceUpdateTaxRules(t *testing.T) {
	for _, tc := range []struct {
		name           string
		current, newID int64
		tax            products.TaxCategory
		want           error
		taxCalls       int
	}{
		{"same_inactive_allowed", 3, 3, products.TaxCategory{Active: false}, nil, 0},
		{"new_inactive", 3, 4, products.TaxCategory{ID: 4, Active: false}, products.ErrTaxCategoryInactive, 1},
		{"new_active", 3, 4, products.TaxCategory{ID: 4, Active: true}, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := validUpdate()
			in.TaxCategoryID = tc.newID
			repo := &productRepoDouble{getOut: products.AdminProduct{Product: products.Product{TaxCategoryID: tc.current}}, taxOut: tc.tax}
			_, err := service(repo).Update(context.Background(), 7, in)
			if !errors.Is(err, tc.want) || repo.taxCalls != tc.taxCalls || ((tc.want == nil) != (repo.updateCalls == 1)) {
				t.Fatal("règle fiscale Update incorrecte")
			}
		})
	}
}

func TestServiceUpdateValidationAndErrors(t *testing.T) {
	invalidInput := validUpdate()
	invalidInput.Name = "   "
	repo := &productRepoDouble{}
	if _, err := service(repo).Update(context.Background(), 7, invalidInput); !errors.Is(err, products.ErrValidation) || repo.getCalls+repo.updateCalls != 0 {
		t.Fatal("UPDATE invalide a appelé le repository")
	}

	repo = &productRepoDouble{getErr: products.ErrProductNotFound}
	if _, err := service(repo).Update(context.Background(), 7, validUpdate()); !errors.Is(err, products.ErrProductNotFound) || repo.updateCalls != 0 {
		t.Fatal("produit UPDATE absent mal mappé")
	}

	technical := errors.New("SENSITIVE_UPDATE")
	repo = &productRepoDouble{getOut: products.AdminProduct{Product: products.Product{TaxCategoryID: 3}}, updateErr: technical}
	_, err := service(repo).Update(context.Background(), 7, validUpdate())
	if !errors.Is(err, technical) || strings.Contains(err.Error(), technical.Error()) {
		t.Fatal("erreur technique UPDATE perdue ou exposée")
	}
}

func TestServiceUpdatePreservesPromotionPriceConflict(t *testing.T) {
	repo := &productRepoDouble{
		getOut:    products.AdminProduct{Product: products.Product{TaxCategoryID: 3}},
		updateErr: products.ErrProductPricePromotionConflict,
	}
	if _, err := service(repo).Update(context.Background(), 7, validUpdate()); !errors.Is(err, products.ErrProductPricePromotionConflict) || repo.updateCalls != 1 {
		t.Fatal("conflit prix Promotion perdu par le Service")
	}
}

func TestServiceRepositoryErrorMappings(t *testing.T) {
	for _, tc := range []struct{ cause, want error }{
		{products.ErrProductReferenceConflict, products.ErrProductReferenceConflict},
		{products.ErrProductCategorySubcategoryMismatch, products.ErrCategorySubcategoryMismatch},
		{products.ErrTaxCategoryNotFound, products.ErrTaxCategoryNotFound},
	} {
		repo := &productRepoDouble{taxOut: products.TaxCategory{Active: true}, createErr: tc.cause}
		_, err := service(repo).Create(context.Background(), validCreate())
		if !errors.Is(err, tc.want) {
			t.Fatal("mapping Repository incorrect")
		}
	}
	technical := errors.New("SENSITIVE")
	repo := &productRepoDouble{taxOut: products.TaxCategory{Active: true}, createErr: technical}
	_, err := service(repo).Create(context.Background(), validCreate())
	if !errors.Is(err, technical) || strings.Contains(err.Error(), "SENSITIVE") {
		t.Fatal("erreur technique perdue ou exposée")
	}
}

func TestServiceGetListDelete(t *testing.T) {
	repo := &productRepoDouble{getOut: products.AdminProduct{Product: products.Product{ID: 1, Active: false}}, listOut: products.ListResult{Items: []products.AdminProduct{{Product: products.Product{Active: true}}, {Product: products.Product{Active: false}}}, Total: 2}}
	s := service(repo)
	got, err := s.GetByID(context.Background(), 1)
	if err != nil || got.Active {
		t.Fatal("produit inactif non lisible")
	}
	for _, id := range []int64{0, -1} {
		if _, err := s.GetByID(context.Background(), id); !errors.Is(err, products.ErrValidation) {
			t.Fatal("id Get invalide accepté")
		}
	}
	result, err := s.List(context.Background(), products.ListInput{Search: "  NeedLe  "})
	if err != nil || repo.listIn != (products.ListParams{Search: "NeedLe", Page: 1, Limit: 80}) || result.Total != 2 {
		t.Fatal("defaults ou search incorrects")
	}
	for _, in := range []products.ListInput{{Page: -1}, {Limit: -1}, {Limit: 101}, {Search: string([]byte{0xff})}} {
		if _, err := s.List(context.Background(), in); !errors.Is(err, products.ErrValidation) {
			t.Fatal("List invalide acceptée")
		}
	}
	if err := s.Delete(context.Background(), 1); err != nil || repo.deleteCalls != 1 {
		t.Fatal("Delete succès incorrect")
	}
	for _, id := range []int64{0, -1} {
		if err := s.Delete(context.Background(), id); !errors.Is(err, products.ErrValidation) {
			t.Fatal("id Delete invalide accepté")
		}
	}
	repo = &productRepoDouble{getErr: products.ErrProductNotFound, deleteErr: products.ErrProductNotFound}
	s = service(repo)
	if _, err := s.GetByID(context.Background(), 9); !errors.Is(err, products.ErrProductNotFound) {
		t.Fatal("Get absent mal mappé")
	}
	if err := s.Delete(context.Background(), 9); !errors.Is(err, products.ErrProductNotFound) {
		t.Fatal("Delete absent mal mappé")
	}
}

func TestServiceExportAdminProductsDelegatesWithoutMutationValidation(t *testing.T) {
	repo := &productRepoDouble{exportOut: []products.ExportProduct{{ID: 7, Unit: "G", MinimumStock: "0", Publications: []products.ExportPublication{}}}}
	result, err := service(repo).ExportAdminProducts(context.Background())
	if err != nil || repo.exportCalls != 1 || len(result) != 1 || result[0].Unit != "G" {
		t.Fatalf("délégation export incorrecte: result=%+v calls=%d err=%v", result, repo.exportCalls, err)
	}
	repo.exportErr = errors.New("database failure")
	if _, err = service(repo).ExportAdminProducts(context.Background()); err == nil || strings.Contains(err.Error(), "database failure") {
		t.Fatalf("erreur export technique incorrecte: %v", err)
	}
}

func TestUpdateInputStructHasNoForbiddenFields(t *testing.T) {
	typ := reflect.TypeOf(products.UpdateInput{})
	for _, name := range []string{"Reference", "ImagePath", "Stock", "Promotion"} {
		if _, ok := typ.FieldByName(name); ok {
			t.Fatalf("champ interdit %s", name)
		}
	}
}
