package products_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/products"
	"foodshop/api/internal/sessions"
)

type handlerService struct {
	createIn                                                   products.CreateInput
	updateIn                                                   products.UpdateInput
	adminUpdateIn                                              products.AdminUpdateInput
	listIn                                                     products.ListInput
	id                                                         int64
	createOut, getOut, updateOut                               products.AdminProduct
	imageOut                                                   products.AdminProduct
	imageReadOut                                               products.ProductImage
	adminListOut                                               products.AdminProductPage
	adminTaxonomyOut                                           products.AdminTaxonomy
	exportOut                                                  []products.ExportProduct
	importOut                                                  products.ProductImportPlan
	importIn                                                   products.ProductImportDocument
	importV2In                                                 products.ProductImportV2Command
	listOut                                                    products.ListResult
	createErr, getErr, listErr, updateErr, deleteErr           error
	imageErr, removeImageErr                                   error
	imageReadErr                                               error
	adminListErr, adminTaxonomyErr                             error
	exportErr                                                  error
	importErr                                                  error
	createCalls, getCalls, listCalls, updateCalls, deleteCalls int
	imageCalls, removeImageCalls                               int
	imageReadCalls                                             int
	adminListCalls, adminTaxonomyCalls                         int
	exportCalls                                                int
	importCalls                                                int
	adminListIn                                                products.AdminListInput
	adminActive                                                bool
	adminActiveVersion                                         time.Time
	imageID                                                    int64
	imageData                                                  []byte
	createAudience                                             catalogaudience.Audience
}

func (s *handlerService) Create(_ context.Context, in products.CreateInput) (products.AdminProduct, error) {
	s.createCalls++
	s.createIn = in
	return s.createOut, s.createErr
}
func (s *handlerService) CreateAdminProduct(ctx context.Context, in products.CreateInput) (products.AdminProduct, error) {
	return s.Create(ctx, in)
}
func (s *handlerService) CreateAdminProductForAudience(ctx context.Context, audience catalogaudience.Audience, in products.CreateInput) (products.AdminProduct, error) {
	s.createAudience = audience
	return s.Create(ctx, in)
}
func (s *handlerService) ListAdminTaxCategories(context.Context) ([]products.TaxCategory, error) {
	return []products.TaxCategory{}, nil
}
func (s *handlerService) GetByID(_ context.Context, id int64) (products.AdminProduct, error) {
	s.getCalls++
	s.id = id
	return s.getOut, s.getErr
}
func (s *handlerService) List(_ context.Context, in products.ListInput) (products.ListResult, error) {
	s.listCalls++
	s.listIn = in
	return s.listOut, s.listErr
}
func (s *handlerService) Update(_ context.Context, id int64, in products.UpdateInput) (products.AdminProduct, error) {
	s.updateCalls++
	s.id = id
	s.updateIn = in
	return s.updateOut, s.updateErr
}
func (s *handlerService) UpdateAdminProduct(_ context.Context, id int64, in products.AdminUpdateInput) (products.AdminProduct, error) {
	s.updateCalls++
	s.id, s.adminUpdateIn = id, in
	return s.updateOut, s.updateErr
}
func (s *handlerService) SetAdminProductActive(_ context.Context, id int64, active bool, version time.Time) (products.AdminActiveResult, error) {
	s.updateCalls++
	s.id = id
	s.adminActive = active
	s.adminActiveVersion = version
	return products.AdminActiveResult{ID: id, Active: active, UpdatedAt: version.Add(time.Second)}, s.updateErr
}
func (s *handlerService) Delete(_ context.Context, id int64) error {
	s.deleteCalls++
	s.id = id
	return s.deleteErr
}
func (s *handlerService) ReplaceImage(_ context.Context, id int64, source io.Reader) (products.AdminProduct, error) {
	s.imageCalls++
	s.imageID = id
	s.imageData, _ = io.ReadAll(source)
	return s.imageOut, s.imageErr
}
func (s *handlerService) RemoveImage(_ context.Context, id int64) error {
	s.removeImageCalls++
	s.imageID = id
	return s.removeImageErr
}
func (s *handlerService) GetImage(_ context.Context, id int64) (products.ProductImage, error) {
	s.imageReadCalls++
	s.imageID = id
	return s.imageReadOut, s.imageReadErr
}
func (s *handlerService) ListAdmin(_ context.Context, in products.AdminListInput, _ time.Time) (products.AdminProductPage, error) {
	s.adminListCalls++
	s.adminListIn = in
	return s.adminListOut, s.adminListErr
}
func (s *handlerService) ListAdminTaxonomy(context.Context) (products.AdminTaxonomy, error) {
	s.adminTaxonomyCalls++
	return s.adminTaxonomyOut, s.adminTaxonomyErr
}
func (s *handlerService) ExportAdminProducts(context.Context) ([]products.ExportProduct, error) {
	s.exportCalls++
	return s.exportOut, s.exportErr
}
func (s *handlerService) ValidateProductImport(_ context.Context, document products.ProductImportDocument) (products.ProductImportPlan, error) {
	s.importCalls++
	s.importIn = document
	return s.importOut, s.importErr
}
func (s *handlerService) ImportProducts(_ context.Context, document products.ProductImportDocument) (products.ProductImportPlan, error) {
	s.importCalls++
	s.importIn = document
	return s.importOut, s.importErr
}
func (s *handlerService) ImportProductsV2(_ context.Context, command products.ProductImportV2Command) (products.ProductImportPlan, error) {
	s.importCalls++
	s.importV2In = command
	return s.importOut, s.importErr
}

func product() products.AdminProduct {
	detail := "d"
	return products.AdminProduct{Product: products.Product{ID: 9, Reference: "REF", Name: "Nom", Detail: &detail, CategoryID: 1, SubcategoryID: 2, PriceCents: 1200, Unit: "PIECE", TaxCategoryID: 3, MinimumStock: "1.000", Active: false, ImagePath: ptr("/secret/storage.jpg"), CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)}, CategoryName: "Cat", SubcategoryName: "Sub", TaxCategoryName: "TVA", TaxRate: "8.10", CurrentStock: "5.500"}
}
func ptr(v string) *string { return &v }
func validCreateJSON(active string) string {
	return `{"reference":"REF","name":"Nom","detail":null,"category_id":"1","subcategory_id":"2","price_cents":1200,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"1.000","active":` + active + `,"initial_stock":"5.500"}`
}
func validAdminCreateJSON(active string) string {
	return `{"name":"Nom","detail":null,"category_id":"1","subcategory_id":"2","price_cents":1200,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"1.000","active":` + active + `}`
}
func validUpdateJSON(active string) string {
	return `{"name":"Nom","detail":null,"category_id":"1","subcategory_id":"2","price_cents":1200,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"3","minimum_stock":"1.000","active":` + active + `}`
}

// Le middleware réel est utilisé afin que le test ne puisse pas inventer la clé
// privée du contexte d'authentification.
type validator struct{ identity sessions.Identity }

func (v validator) Validate(context.Context, string) (sessions.Identity, error) {
	return v.identity, nil
}
func withIdentity(h http.Handler, id int64) http.Handler {
	return auth.RequireAuthentication(validator{sessions.Identity{UserID: id}}, auth.CookieConfig{LocalHTTP: true})(h)
}
func jsonRequest(method, target, body string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}
func serveCreate(s *handlerService, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := jsonRequest(http.MethodPost, "/admin/products", body)
	r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
	withIdentity(http.HandlerFunc(products.NewHandler(s).Create), 42).ServeHTTP(w, r)
	return w
}

func serveAdminCreate(s *handlerService, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := jsonRequest(http.MethodPost, "/admin/products?customer_type=INDIVIDUAL", body)
	r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
	withIdentity(http.HandlerFunc(products.NewHandler(s).CreateAdmin), 42).ServeHTTP(w, r)
	return w
}

func serveAdminActive(s *handlerService, id, body, contentType string, active bool) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/admin/products/"+id, strings.NewReader(body))
	r.SetPathValue("id", id)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	handler := products.NewHandler(s)
	if active {
		handler.ActivateAdmin(w, r)
	} else {
		handler.DeactivateAdmin(w, r)
	}
	return w
}

func TestAdminActiveHandlerContract(t *testing.T) {
	const version = "2026-01-02T03:04:05.123456Z"
	for _, active := range []bool{false, true} {
		s := &handlerService{}
		w := serveAdminActive(s, "9", `{"expected_updated_at":"`+version+`"}`, "application/json", active)
		if w.Code != http.StatusOK || s.updateCalls != 1 || s.id != 9 || s.adminActive != active ||
			s.adminActiveVersion.UTC().Format(time.RFC3339Nano) != version ||
			!strings.Contains(w.Body.String(), `"active":`+strconv.FormatBool(active)) {
			t.Fatalf("action active=%t incorrecte: status=%d body=%s", active, w.Code, w.Body.String())
		}
	}
}

func TestAdminActiveHandlerRejectsInvalidRequests(t *testing.T) {
	valid := `{"expected_updated_at":"2026-01-02T03:04:05Z"}`
	for _, test := range []struct {
		name, id, body, contentType string
		status                      int
	}{
		{"leading_zero", "01", valid, "application/json", http.StatusBadRequest},
		{"zero", "0", valid, "application/json", http.StatusBadRequest},
		{"negative", "-1", valid, "application/json", http.StatusBadRequest},
		{"letters", "abc", valid, "application/json", http.StatusBadRequest},
		{"overflow", "9223372036854775808", valid, "application/json", http.StatusBadRequest},
		{"unknown", "9", `{"expected_updated_at":"2026-01-02T03:04:05Z","extra":true}`, "application/json", http.StatusBadRequest},
		{"duplicate", "9", `{"expected_updated_at":"2026-01-02T03:04:05Z","expected_updated_at":"2026-01-02T03:04:05Z"}`, "application/json", http.StatusBadRequest},
		{"wrong_type", "9", `{"expected_updated_at":1}`, "application/json", http.StatusBadRequest},
		{"multiple_documents", "9", valid + `{}`, "application/json", http.StatusBadRequest},
		{"bad_content_type", "9", valid, "text/plain", http.StatusUnsupportedMediaType},
		{"invalid_time", "9", `{"expected_updated_at":"tomorrow"}`, "application/json", http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := &handlerService{}
			w := serveAdminActive(s, test.id, test.body, test.contentType, false)
			if w.Code != test.status || s.updateCalls != 0 {
				t.Fatalf("requête invalide acceptée: status=%d calls=%d body=%s", w.Code, s.updateCalls, w.Body.String())
			}
		})
	}
}

func TestAdminActiveHandlerMapsConflicts(t *testing.T) {
	for _, conflict := range []error{products.ErrProductVersionConflict, products.ErrProductStateConflict} {
		s := &handlerService{updateErr: conflict}
		w := serveAdminActive(s, "9", `{"expected_updated_at":"2026-01-02T03:04:05Z"}`, "application/json", false)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"code":"stale_product"`) {
			t.Fatalf("conflit incorrect: status=%d body=%s", w.Code, w.Body.String())
		}
	}
}

func TestHandlerCreate(t *testing.T) {
	for _, active := range []string{"true", "false"} {
		t.Run(active, func(t *testing.T) {
			s := &handlerService{createOut: product()}
			w := serveCreate(s, validCreateJSON(active))
			if w.Code != 201 || s.createCalls != 1 || s.createIn.CreatedBy == nil || *s.createIn.CreatedBy != 42 || s.createIn.Active != (active == "true") || w.Header().Get("Location") != "/admin/products/9" {
				t.Fatal("Create incorrect")
			}
		})
	}
	t.Run("charset", func(t *testing.T) {
		s := &handlerService{createOut: product()}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(validCreateJSON("true")))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "token"})
		withIdentity(http.HandlerFunc(products.NewHandler(s).Create), 42).ServeHTTP(w, r)
		if w.Code != http.StatusCreated || s.createCalls != 1 {
			t.Fatal("application/json avec charset refusé")
		}
	})
}

func TestHandlerCreatePreservesSQLLikeProductFieldsAsData(t *testing.T) {
	detail := `Détail é ç İ 東京 '; SELECT 1; --`
	origin := `O'Connor %_\ UNION SELECT`
	body := map[string]any{
		"reference": "ROBERT'); SELECT 1;--", "name": `Nom " ; --`, "detail": detail,
		"category_id": "1", "subcategory_id": "2", "price_cents": 1200, "unit": "PIECE",
		"unit_quantity": nil, "unit_content_value": nil, "unit_content_unit": nil, "weight_kg": nil,
		"origin": origin, "tax_category_id": "3", "minimum_stock": "1.000", "active": true, "initial_stock": "5.500",
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	service := &handlerService{createOut: product()}
	response := serveCreate(service, string(encoded))
	if response.Code != http.StatusCreated || service.createCalls != 1 || service.createIn.Reference != body["reference"] ||
		service.createIn.Name != body["name"] || service.createIn.Detail == nil || *service.createIn.Detail != detail ||
		service.createIn.Origin == nil || *service.createIn.Origin != origin {
		t.Fatalf("status=%d input=%+v body=%s", response.Code, service.createIn, response.Body.String())
	}
}

func TestAdminCreateHandlerUsesServerGeneratedReference(t *testing.T) {
	s := &handlerService{createOut: product()}
	w := serveAdminCreate(s, validAdminCreateJSON("true"))
	if w.Code != http.StatusCreated || s.createCalls != 1 || s.createIn.Reference != "" ||
		s.createAudience != catalogaudience.Individual || !strings.Contains(w.Body.String(), `"reference":"REF"`) {
		t.Fatalf("création Admin automatique incorrecte: status=%d input=%+v body=%s", w.Code, s.createIn, w.Body.String())
	}

	s = &handlerService{createOut: product()}
	withReference := strings.TrimSuffix(validAdminCreateJSON("true"), "}") + `,"reference":"CLIENT-REF"}`
	w = serveAdminCreate(s, withReference)
	if w.Code != http.StatusBadRequest || s.createCalls != 0 {
		t.Fatalf("référence client acceptée: status=%d calls=%d", w.Code, s.createCalls)
	}
}
func TestHandlerCreateRejectsInvalidRequests(t *testing.T) {
	valid := validCreateJSON("true")
	cases := []struct {
		name, body, content string
		status              int
	}{
		{"active_absent", strings.Replace(valid, `,"active":true`, "", 1), "application/json", 400},
		{"created_by", strings.TrimSuffix(valid, "}") + `,"created_by":"42"}`, "application/json", 400},
		{"image_path", strings.TrimSuffix(valid, "}") + `,"image_path":"x"}`, "application/json", 400},
		{"unknown", strings.TrimSuffix(valid, "}") + `,"unexpected":1}`, "application/json", 400},
		{"malformed", "{", "application/json", 400}, {"empty", "", "application/json", 400}, {"second", valid + `{}`, "application/json", 400}, {"content_type", valid, "text/plain", 415},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &handlerService{}
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.content)
			r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "x"})
			withIdentity(http.HandlerFunc(products.NewHandler(s).Create), 42).ServeHTTP(w, r)
			if w.Code != tc.status || s.createCalls != 0 {
				t.Fatalf("status=%d calls=%d", w.Code, s.createCalls)
			}
		})
	}
}
func TestHandlerCreateErrorMappingAndNoLeak(t *testing.T) {
	secret := "postgres secret"
	for _, tc := range []struct {
		err    error
		status int
	}{{products.ValidationError{Field: "name", Reason: "bad"}, 400}, {products.ErrProductReferenceConflict, 409}, {errors.New(secret), 500}} {
		s := &handlerService{createErr: tc.err}
		w := serveCreate(s, validCreateJSON("true"))
		if w.Code != tc.status || strings.Contains(w.Body.String(), secret) {
			t.Fatal("mapping Create incorrect")
		}
	}
}

func TestHandlerGetByID(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"7", nil, 200, 1}, {"abc", nil, 400, 0}, {"0", nil, 400, 0}, {"-1", nil, 400, 0}, {"9223372036854775808", nil, 400, 0}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET"), 500, 1}} {
		s := &handlerService{getOut: product(), getErr: tc.err}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("id", tc.id)
		products.NewHandler(s).GetByID(w, r)
		if w.Code != tc.status || s.getCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("GetByID incorrect")
		}
	}
}

func TestHandlerList(t *testing.T) {
	cases := []struct {
		query  string
		status int
		want   products.ListInput
		calls  int
	}{{"", 200, products.ListInput{}, 1}, {"?page=2&limit=20", 200, products.ListInput{Page: 2, Limit: 20}, 1}, {"?q=%20abc%20", 200, products.ListInput{Search: " abc "}, 1}, {"?page=x", 400, products.ListInput{}, 0}, {"?limit=x", 400, products.ListInput{}, 0}, {"?page=1%20OR%201%3D1", 400, products.ListInput{}, 0}, {"?limit=1%3BSELECT", 400, products.ListInput{}, 0}, {"?limit=9223372036854775808", 400, products.ListInput{}, 0}, {"?limti=20", 400, products.ListInput{}, 0}, {"?page=1&page=2", 400, products.ListInput{}, 0}, {"?q=a&q=b", 400, products.ListInput{}, 0}}
	for _, tc := range cases {
		s := &handlerService{listOut: products.ListResult{Items: []products.AdminProduct{product()}, Total: 123}}
		w := httptest.NewRecorder()
		products.NewHandler(s).List(w, httptest.NewRequest(http.MethodGet, "/"+tc.query, nil))
		if w.Code != tc.status || s.listCalls != tc.calls || !reflect.DeepEqual(s.listIn, tc.want) {
			t.Fatalf("query %s incorrecte", tc.query)
		}
		if tc.status == 200 && !strings.Contains(w.Body.String(), `"page":`) {
			t.Fatal("enveloppe absente")
		}
		if tc.query == "" && (!strings.Contains(w.Body.String(), `"page":1`) || !strings.Contains(w.Body.String(), `"limit":80`) || !strings.Contains(w.Body.String(), `"total":123`)) {
			t.Fatal("pagination par défaut incorrecte")
		}
	}
	for _, tc := range []struct {
		err    error
		status int
	}{{products.ValidationError{Field: "page", Reason: "bad"}, 400}, {errors.New("SECRET"), 500}} {
		s := &handlerService{listErr: tc.err}
		w := httptest.NewRecorder()
		products.NewHandler(s).List(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("erreur List incorrecte")
		}
	}
}

func TestHandlerListAdminContract(t *testing.T) {
	stock := "0.000"
	service := &handlerService{adminListOut: products.AdminProductPage{Total: 9007199254740993, Items: []products.AdminProductSummary{{
		ID: 9007199254740993, CategoryID: 2, SubcategoryID: 3, TaxCategoryID: 4,
		Reference: "REF", Name: "Produit", CategoryName: "Inactive", SubcategoryName: "Sous-catégorie",
		PriceCents: 810, TaxRate: "8.10", Unit: "PIECE", StockQuantity: &stock, MinimumStock: "1.000",
		PromotionExists: true, PromotionStatus: "EFFECTIVE",
	}}}}
	w := httptest.NewRecorder()
	products.NewHandler(service).ListAdmin(w, httptest.NewRequest(http.MethodGet, "/?page=2&limit=40&q=%25_%5C%C3%A9&active=false&category_id=2&subcategory_id=3", nil))
	if w.Code != http.StatusOK || service.adminListCalls != 1 || service.adminListIn.Search != `%_\é` || service.adminListIn.Active == nil || *service.adminListIn.Active {
		t.Fatalf("requête Admin incorrecte: status=%d input=%+v", w.Code, service.adminListIn)
	}
	var response map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	items := response["items"].([]any)
	item := items[0].(map[string]any)
	if response["total"] != "9007199254740993" || item["id"] != "9007199254740993" || item["stock_quantity"] != "0.000" || item["tax_rate"] != "8.10" || item["promotion_status"] != "EFFECTIVE" {
		t.Fatalf("DTO Admin inexact: %s", w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("Cache-Control no-store absent")
	}
}

func TestHandlerListAdminRejectsInvalidQueries(t *testing.T) {
	queries := []string{"?unknown=1", "?active=yes", "?page=0", "?limit=101", "?category_id=01", "?category_id=1%20OR%201%3D1", "?subcategory_id=0", "?subcategory_id=1%3BSELECT", "?q=a&q=b", "?active=true&active=false", "?q=" + strings.Repeat("é", 101)}
	for _, query := range queries {
		service := &handlerService{}
		w := httptest.NewRecorder()
		products.NewHandler(service).ListAdmin(w, httptest.NewRequest(http.MethodGet, "/"+query, nil))
		if w.Code != http.StatusBadRequest || service.adminListCalls != 0 {
			t.Fatalf("requête invalide acceptée: %s", query)
		}
	}
}

func TestHandlerListAdminPreservesNullStockAndTaxonomyIDs(t *testing.T) {
	service := &handlerService{adminListOut: products.AdminProductPage{Items: []products.AdminProductSummary{{ID: 1, StockQuantity: nil}}}, adminTaxonomyOut: products.AdminTaxonomy{
		Categories:    []products.AdminTaxonomyCategory{{ID: 9007199254740993, Name: "Cat", Active: false}},
		Subcategories: []products.AdminTaxonomySubcategory{{ID: 7, CategoryID: 9007199254740993, Name: "Sub", Active: true}},
	}}
	w := httptest.NewRecorder()
	products.NewHandler(service).ListAdmin(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(w.Body.String(), `"stock_quantity":null`) {
		t.Fatalf("stock absent perdu: %s", w.Body.String())
	}
	w = httptest.NewRecorder()
	products.NewHandler(service).ListAdminTaxonomy(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"id":"9007199254740993"`) || !strings.Contains(w.Body.String(), `"category_id":"9007199254740993"`) {
		t.Fatalf("taxonomie inexacte: %s", w.Body.String())
	}
}

func TestHandlerUpdate(t *testing.T) {
	s := &handlerService{updateOut: product()}
	w := httptest.NewRecorder()
	r := jsonRequest(http.MethodPut, "/", validUpdateJSON("false"))
	r.SetPathValue("id", "7")
	products.NewHandler(s).Update(w, r)
	if w.Code != 200 || s.updateCalls != 1 || s.id != 7 || s.updateIn.Active {
		t.Fatal("Update valide incorrect")
	}
	for _, field := range []string{`"reference":"R",`, `"image_path":"x",`, `"stock":"1",`, `"promotion":true,`} {
		s := &handlerService{}
		w := httptest.NewRecorder()
		r := jsonRequest(http.MethodPut, "/", "{"+field+strings.TrimPrefix(validUpdateJSON("true"), "{"))
		r.SetPathValue("id", "7")
		products.NewHandler(s).Update(w, r)
		if w.Code != 400 || s.updateCalls != 0 {
			t.Fatal("champ interdit accepté")
		}
	}
	for _, tc := range []struct {
		id, body string
		err      error
		status   int
	}{{"0", validUpdateJSON("true"), nil, 400}, {"7", strings.Replace(validUpdateJSON("true"), `,"active":true`, "", 1), nil, 400}, {"7", validUpdateJSON("true"), products.ValidationError{}, 400}, {"7", validUpdateJSON("true"), products.ErrProductNotFound, 404}, {"7", validUpdateJSON("true"), products.ErrProductReferenceConflict, 409}, {"7", validUpdateJSON("true"), products.ErrProductPricePromotionConflict, 409}, {"7", validUpdateJSON("true"), errors.New("SECRET"), 500}} {
		s := &handlerService{updateErr: tc.err}
		w := httptest.NewRecorder()
		r := jsonRequest(http.MethodPut, "/", tc.body)
		r.SetPathValue("id", tc.id)
		products.NewHandler(s).Update(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal("Update mapping incorrect")
		}
	}
}

func TestHandlerDelete(t *testing.T) {
	for _, tc := range []struct {
		id            string
		err           error
		status, calls int
	}{{"7", nil, 204, 1}, {"abc", nil, 400, 0}, {"7", products.ErrProductNotFound, 404, 1}, {"7", errors.New("SECRET"), 500, 1}} {
		s := &handlerService{deleteErr: tc.err}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodDelete, "/", nil)
		r.SetPathValue("id", tc.id)
		products.NewHandler(s).Delete(w, r)
		if w.Code != tc.status || s.deleteCalls != tc.calls || strings.Contains(w.Body.String(), "SECRET") || (tc.status == 204 && w.Body.Len() != 0) {
			t.Fatal("Delete incorrect")
		}
	}
}

func TestHandlerResponseContract(t *testing.T) {
	s := &handlerService{getOut: product()}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.SetPathValue("id", strconvInt(math.MaxInt64))
	s.getOut.ID = math.MaxInt64
	products.NewHandler(s).GetByID(w, r)
	var payload map[string]any
	if json.Unmarshal(w.Body.Bytes(), &payload) != nil {
		t.Fatal("JSON invalide")
	}
	p := payload["product"].(map[string]any)
	for _, key := range []string{"detail", "origin", "weight_kg", "unit_quantity", "unit_content_value", "unit_content_unit"} {
		if _, ok := p[key]; !ok {
			t.Fatal("champ null absent")
		}
	}
	if _, ok := p["image_path"]; ok || strings.Contains(w.Body.String(), "/secret/") || p["current_stock"] != "5.500" || p["tax_rate"] != "8.10" || p["has_custom_image"] != true {
		t.Fatal("contrat réponse incorrect")
	}
	if p["image_url"] != "/admin/products/9223372036854775807/image" {
		t.Fatal("image_url calculée incorrectement")
	}
}
func strconvInt(v int64) string { return fmt.Sprintf("%d", v) }
