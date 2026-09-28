package http

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
)

type productServiceDouble struct {
	listCalls, taxonomyCalls, exportCalls, importCalls, createCalls, getCalls, updateCalls, deleteCalls int
	imageCalls, removeImageCalls                                                                        int
	createdBy                                                                                           *int64
	importV2In                                                                                          products.ProductImportV2Command
	listErr, importErr, createErr, getErr, updateErr, deleteErr                                         error
}

func (s *productServiceDouble) ExportAdminProducts(context.Context) ([]products.ExportProduct, error) {
	s.exportCalls++
	return []products.ExportProduct{}, s.listErr
}

func (s *productServiceDouble) ValidateProductImport(context.Context, products.ProductImportDocument) (products.ProductImportPlan, error) {
	s.importCalls++
	return products.ProductImportPlan{Valid: true, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{}}, nil
}

func (s *productServiceDouble) ImportProducts(context.Context, products.ProductImportDocument) (products.ProductImportPlan, error) {
	s.importCalls++
	return products.ProductImportPlan{Valid: true, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{}}, nil
}

func (s *productServiceDouble) ImportProductsV2(_ context.Context, command products.ProductImportV2Command) (products.ProductImportPlan, error) {
	s.importCalls++
	s.importV2In = command
	return products.ProductImportPlan{Valid: true, Summary: products.ProductImportSummary{Total: len(command.Document.Products)}, Operations: []products.ProductImportOperation{}, Errors: []products.ProductImportError{}}, s.importErr
}

// La suite teste volontairement les priorités de middleware et la conservation exacte du
// body/import key : une erreur d'authentification doit précéder toute interprétation métier.
func TestRouterProductsImportV2PassesExactBodyIdentityAndKey(t *testing.T) {
	const body = `{"schema_version":2,"product_count":0,"products":[]}`
	service := &productServiceDouble{}
	validator := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: "ADMIN"}}
	request := httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	request.Header.Set("Idempotency-Key", "import-v2-key")
	response := httptest.NewRecorder()
	newProductRouter(service, validator).ServeHTTP(response, request)
	if response.Code != http.StatusOK || service.importCalls != 1 || service.importV2In.AdminUserID != 42 || service.importV2In.IdempotencyKey != "import-v2-key" || service.importV2In.RequestSHA256 != sha256.Sum256([]byte(body)) {
		t.Fatalf("PUT V2 incorrect: status=%d calls=%d command=%+v body=%s", response.Code, service.importCalls, service.importV2In, response.Body.String())
	}

	service = &productServiceDouble{importErr: products.ErrProductImportIdempotencyConflict}
	response = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	request.Header.Set("Idempotency-Key", "import-v2-key")
	newProductRouter(service, validator).ServeHTTP(response, request)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"idempotency_conflict"`) {
		t.Fatalf("conflit idempotence incorrect: status=%d body=%s", response.Code, response.Body.String())
	}
}

func (s *productServiceDouble) Create(_ context.Context, input products.CreateInput) (products.AdminProduct, error) {
	s.createCalls++
	s.createdBy = input.CreatedBy
	return products.AdminProduct{Product: products.Product{ID: 12, Name: input.Name,
		CategoryID: input.CategoryID, SubcategoryID: input.SubcategoryID, PriceCents: input.PriceCents,
		Unit: input.Unit, TaxCategoryID: input.TaxCategoryID, MinimumStock: input.MinimumStock, Active: input.Active}}, s.createErr
}
func (s *productServiceDouble) CreateAdminProduct(ctx context.Context, input products.CreateInput) (products.AdminProduct, error) {
	return s.Create(ctx, input)
}
func (s *productServiceDouble) CreateAdminProductForAudience(ctx context.Context, _ catalogaudience.Audience, input products.CreateInput) (products.AdminProduct, error) {
	return s.Create(ctx, input)
}
func (*productServiceDouble) ListAdminTaxCategories(context.Context) ([]products.TaxCategory, error) {
	return []products.TaxCategory{}, nil
}
func (s *productServiceDouble) GetByID(context.Context, int64) (products.AdminProduct, error) {
	s.getCalls++
	return products.AdminProduct{Product: products.Product{ID: 12}}, s.getErr
}
func (s *productServiceDouble) List(context.Context, products.ListInput) (products.ListResult, error) {
	s.listCalls++
	return products.ListResult{Items: []products.AdminProduct{}}, s.listErr
}
func (s *productServiceDouble) ListAdmin(context.Context, products.AdminListInput, time.Time) (products.AdminProductPage, error) {
	s.listCalls++
	return products.AdminProductPage{Items: []products.AdminProductSummary{}}, s.listErr
}

func (s *productServiceDouble) ListAdminTaxonomy(context.Context) (products.AdminTaxonomy, error) {
	s.taxonomyCalls++
	return products.AdminTaxonomy{}, nil
}
func (s *productServiceDouble) Update(_ context.Context, id int64, input products.UpdateInput) (products.AdminProduct, error) {
	s.updateCalls++
	return products.AdminProduct{Product: products.Product{ID: id, Name: input.Name, CategoryID: input.CategoryID,
		SubcategoryID: input.SubcategoryID, PriceCents: input.PriceCents, Unit: input.Unit,
		TaxCategoryID: input.TaxCategoryID, MinimumStock: input.MinimumStock, Active: input.Active}}, s.updateErr
}
func (s *productServiceDouble) UpdateAdminProduct(_ context.Context, id int64, input products.AdminUpdateInput) (products.AdminProduct, error) {
	s.updateCalls++
	return products.AdminProduct{Product: products.Product{ID: id, Name: input.Name}}, s.updateErr
}
func (s *productServiceDouble) SetAdminProductActive(_ context.Context, id int64, active bool, version time.Time) (products.AdminActiveResult, error) {
	s.updateCalls++
	return products.AdminActiveResult{ID: id, Active: active, UpdatedAt: version.Add(time.Second)}, s.updateErr
}
func (s *productServiceDouble) Delete(context.Context, int64) error {
	s.deleteCalls++
	return s.deleteErr
}
func (s *productServiceDouble) ReplaceImage(_ context.Context, id int64, source io.Reader) (products.AdminProduct, error) {
	s.imageCalls++
	_, _ = io.Copy(io.Discard, source)
	return products.AdminProduct{Product: products.Product{ID: id}}, nil
}
func (s *productServiceDouble) RemoveImage(context.Context, int64) error {
	s.removeImageCalls++
	return nil
}
func (s *productServiceDouble) GetImage(context.Context, int64) (products.ProductImage, error) {
	s.imageCalls++
	return products.ProductImage{ContentType: "image/png", Content: strings.NewReader("png"), Size: 3, ETag: `"etag"`, Close: func() error { return nil }}, nil
}

func newProductRouter(service *productServiceDouble, validator *categorySessionDouble) *http.ServeMux {
	config := auth.CookieConfig{LocalHTTP: true}
	return NewRouter(auth.NewHandler(nil, nil, config), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil),
		products.NewHandler(service), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, config),
		auth.RequireMutationAuthentication(validator, config))
}

func productRequest(method, path, csrf string) *http.Request {
	body := ""
	if (method == http.MethodPost && path == "/admin/products/import/validate") || (method == http.MethodPut && path == "/admin/products/import") {
		body = `{"schema_version":1,"exported_at":"2026-01-01T00:00:00Z","product_count":0,"products":[]}`
	} else if method == http.MethodPost && (strings.HasSuffix(path, "/activate") || strings.HasSuffix(path, "/deactivate")) {
		body = `{"expected_updated_at":"2026-01-01T00:00:00Z"}`
	} else if method == http.MethodPost {
		body = `{"name":"Produit","category_id":"1","subcategory_id":"2","price_cents":100,"unit":"PIECE","tax_category_id":"3","minimum_stock":"0","active":true}`
	}
	if method == http.MethodPatch {
		body = `{"name":"Produit","category_id":"1","subcategory_id":"2","price_cents":100,"unit":"PIECE","tax_category_id":"3","minimum_stock":"0","expected_updated_at":"2026-01-01T00:00:00Z"}`
	} else if method == http.MethodPut && path != "/admin/products/import" {
		body = `{"name":"Produit","category_id":"1","subcategory_id":"2","price_cents":100,"unit":"PIECE","tax_category_id":"3","minimum_stock":"0","active":false}`
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	if csrf != "" {
		r.Header.Set("X-CSRF-Token", csrf)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func TestRouterProductsReadAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, role string
		sessionErr               error
		status, list, get        int
	}{
		{"admin_list", "GET", "/admin/products", "ADMIN", nil, 200, 1, 0},
		{"admin_export", "GET", "/admin/products/export", "ADMIN", nil, 200, 0, 0},
		{"admin_taxonomy", "GET", "/admin/product-taxonomy", "ADMIN", nil, 200, 0, 0},
		{"admin_tax_categories", "GET", "/admin/tax-categories", "ADMIN", nil, 200, 0, 0},
		{"head_list", "HEAD", "/admin/products", "ADMIN", nil, 200, 1, 0},
		{"admin_detail", "GET", "/admin/products/12", "ADMIN", nil, 200, 0, 1},
		{"user", "GET", "/admin/products", "USER", nil, 403, 0, 0},
		{"employee", "GET", "/admin/products/12", "EMPLOYEE", nil, 403, 0, 0},
		{"anonymous", "GET", "/admin/products", "", sessions.ErrInvalidSession, 401, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &productServiceDouble{}
			v := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newProductRouter(s, v).ServeHTTP(w, productRequest(tc.method, tc.path, ""))
			if w.Code != tc.status || s.listCalls != tc.list || s.getCalls != tc.get || v.validateCalls != 1 || v.csrfCalls != 0 {
				t.Fatal("protection lecture Products incorrecte")
			}
			if tc.name == "admin_export" && s.exportCalls != 1 {
				t.Fatal("route export Products non appelée")
			}
		})
	}
}

func TestRouterProductsMutationPriority(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, role, csrf string
		sessionErr                     error
		status, calls                  int
		code                           string
	}{
		{"session_before_csrf", "POST", "/admin/products", "", "", sessions.ErrInvalidSession, 401, 0, "unauthorized"},
		{"csrf_absent", "POST", "/admin/products", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"csrf_incorrect", "POST", "/admin/products", "ADMIN", "WRONG", nil, 403, 0, "csrf_invalid"},
		{"import_csrf_absent", "POST", "/admin/products/import/validate", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"import_apply_csrf_absent", "PUT", "/admin/products/import", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"put_csrf_absent", "PUT", "/admin/products/12", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"deactivate_csrf_absent", "POST", "/admin/products/12/deactivate", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"delete_csrf_absent", "DELETE", "/admin/products/12", "ADMIN", "", nil, 403, 0, "csrf_invalid"},
		{"delete_csrf_malformed", "DELETE", "/admin/products/12", "ADMIN", "!", nil, 403, 0, "csrf_invalid"},
		{"user_after_csrf", "POST", "/admin/products", "USER", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"import_user_after_csrf", "POST", "/admin/products/import/validate", "USER", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"import_apply_user_after_csrf", "PUT", "/admin/products/import", "USER", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"employee_after_csrf", "DELETE", "/admin/products/12", "EMPLOYEE", "VALID_CSRF", nil, 403, 0, "forbidden"},
		{"admin_post", "POST", "/admin/products", "ADMIN", "VALID_CSRF", nil, 201, 1, ""},
		{"admin_import_validate", "POST", "/admin/products/import/validate", "ADMIN", "VALID_CSRF", nil, 200, 1, ""},
		{"admin_import_apply", "PUT", "/admin/products/import", "ADMIN", "VALID_CSRF", nil, 200, 1, ""},
		{"admin_put", "PUT", "/admin/products/12", "ADMIN", "VALID_CSRF", nil, 200, 1, ""},
		{"admin_patch", "PATCH", "/admin/products/12", "ADMIN", "VALID_CSRF", nil, 200, 1, ""},
		{"admin_delete", "DELETE", "/admin/products/12", "ADMIN", "VALID_CSRF", nil, 204, 1, ""},
		{"admin_deactivate", "POST", "/admin/products/12/deactivate", "ADMIN", "VALID_CSRF", nil, 200, 1, ""},
		{"admin_activate", "POST", "/admin/products/12/activate", "ADMIN", "VALID_CSRF", nil, 200, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &productServiceDouble{}
			v := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newProductRouter(s, v).ServeHTTP(w, productRequest(tc.method, tc.path, tc.csrf))
			calls := s.createCalls + s.updateCalls + s.deleteCalls + s.importCalls
			if w.Code != tc.status || calls != tc.calls || v.validateCalls != 0 || v.csrfCalls != 1 {
				t.Fatal("priorité mutation Products incorrecte")
			}
			if tc.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatal("code public incorrect")
			}
			if tc.name == "admin_post" && (s.createdBy == nil || *s.createdBy != 42) {
				t.Fatal("CreatedBy ne vient pas de l'identité")
			}
		})
	}
}

func TestRouterProductsNoSessionAndUserAllRoutes(t *testing.T) {
	routes := []struct{ method, path string }{{"GET", "/admin/products"}, {"GET", "/admin/products/export"}, {"GET", "/admin/product-taxonomy"}, {"GET", "/admin/tax-categories"}, {"GET", "/admin/products/12"}, {"POST", "/admin/products"}, {"POST", "/admin/products/import/validate"}, {"PUT", "/admin/products/import"}, {"PUT", "/admin/products/12"}, {"POST", "/admin/products/12/activate"}, {"POST", "/admin/products/12/deactivate"}, {"DELETE", "/admin/products/12"}}
	for _, route := range routes {
		t.Run("anonymous_"+route.method+route.path, func(t *testing.T) {
			s := &productServiceDouble{}
			v := &categorySessionDouble{}
			request := httptest.NewRequest(route.method, route.path, nil)
			w := httptest.NewRecorder()
			newProductRouter(s, v).ServeHTTP(w, request)
			if w.Code != 401 || v.validateCalls+v.csrfCalls != 0 || !strings.Contains(w.Body.String(), `"code":"unauthorized"`) {
				t.Fatal("route sans session non refusée")
			}
		})
		t.Run("user_"+route.method+route.path, func(t *testing.T) {
			s := &productServiceDouble{}
			v := &categorySessionDouble{identity: sessions.Identity{UserID: 7, Role: "USER"}}
			w := httptest.NewRecorder()
			newProductRouter(s, v).ServeHTTP(w, productRequest(route.method, route.path, "VALID_CSRF"))
			if w.Code != 403 || s.exportCalls != 0 || !strings.Contains(w.Body.String(), `"code":"forbidden"`) {
				t.Fatal("route USER non refusée")
			}
		})
	}
}

func TestRouterProductsPreservesHandlerStatuses(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		err          error
		status       int
	}{
		{"POST", "/admin/products", products.ValidationError{Field: "name", Reason: "bad"}, 400},
		{"GET", "/admin/products/12", products.ErrProductNotFound, 404},
		{"POST", "/admin/products", products.ErrProductReferenceConflict, 409},
		{"PUT", "/admin/products/12", products.ErrProductPricePromotionConflict, 409},
		{"GET", "/admin/products", errors.New("SENSITIVE"), 500},
	} {
		s := &productServiceDouble{}
		s.createErr, s.getErr, s.listErr = tc.err, tc.err, tc.err
		s.updateErr = tc.err
		v := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: "ADMIN"}}
		w := httptest.NewRecorder()
		newProductRouter(s, v).ServeHTTP(w, productRequest(tc.method, tc.path, "VALID_CSRF"))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "SENSITIVE") {
			t.Fatalf("status Router=%d attendu=%d", w.Code, tc.status)
		}
	}
}

func TestRouterProductsMethodsPathsAndScope(t *testing.T) {
	for _, tc := range []struct {
		method, path, allow string
		status              int
	}{
		{"POST", "/admin/products/1", "DELETE, GET, HEAD, PATCH, PUT", 405},
		{"PUT", "/admin/products", "GET, HEAD, POST", 405},
		{"POST", "/admin/products/export", "DELETE, GET, HEAD, PATCH, PUT", 405},
		{"GET", "/admin/products/import/validate", "POST", 405},
		{"PUT", "/admin/products/import/validate", "POST", 405},
		{"POST", "/admin/products/import", "DELETE, GET, HEAD, PATCH, PUT", 405},
		{"GET", "/admin/products/", "", 404},
		{"GET", "/admin/products/1/", "", 404},
		{"GET", "/admin/products/1/image/", "", 404},
		{"POST", "/admin/products/1/image", "DELETE, GET, HEAD, PUT", 405},
		{"PATCH", "/admin/products/1/image", "DELETE, GET, HEAD, PUT", 405},
		{"GET", "/products/1/image", "", 404},
		{"GET", "/products", "", 404},
		{"GET", "/shop/products", "", 404},
		{"GET", "/public/products", "", 404},
	} {
		s := &productServiceDouble{}
		v := &categorySessionDouble{}
		w := httptest.NewRecorder()
		newProductRouter(s, v).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status || w.Header().Get("Allow") != tc.allow || v.validateCalls+v.csrfCalls != 0 || s.listCalls+s.createCalls+s.getCalls+s.updateCalls+s.deleteCalls != 0 {
			t.Fatalf("%s %s: status=%d allow=%q", tc.method, tc.path, w.Code, w.Header().Get("Allow"))
		}
	}
}

func routerImageRequest(t *testing.T, method, csrf string, cookie bool) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "ignored.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("validated by service double"))
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, "/admin/products/12/image", &body)
	if method == http.MethodPut {
		request.Header.Set("Content-Type", writer.FormDataContentType())
	}
	if cookie {
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	return request
}

func TestRouterProductImageAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, method, role, csrf string
		cookie                   bool
		sessionErr               error
		status, calls            int
		code                     string
	}{
		{"put_anonymous", "PUT", "", "", false, nil, 401, 0, "unauthorized"},
		{"delete_anonymous", "DELETE", "", "", false, nil, 401, 0, "unauthorized"},
		{"session_before_csrf", "PUT", "", "", true, sessions.ErrInvalidSession, 401, 0, "unauthorized"},
		{"user", "PUT", "USER", "VALID_CSRF", true, nil, 403, 0, "forbidden"},
		{"employee", "DELETE", "EMPLOYEE", "VALID_CSRF", true, nil, 403, 0, "forbidden"},
		{"csrf_absent", "PUT", "ADMIN", "", true, nil, 403, 0, "csrf_invalid"},
		{"admin_put", "PUT", "ADMIN", "VALID_CSRF", true, nil, 200, 1, ""},
		{"admin_delete", "DELETE", "ADMIN", "VALID_CSRF", true, nil, 204, 1, ""},
		{"get_anonymous", "GET", "", "", false, nil, 401, 0, "unauthorized"},
		{"get_user", "GET", "USER", "", true, nil, 403, 0, "forbidden"},
		{"get_employee", "GET", "EMPLOYEE", "", true, nil, 403, 0, "forbidden"},
		{"get_admin_no_csrf", "GET", "ADMIN", "", true, nil, 200, 1, ""},
		{"head_admin_no_csrf", "HEAD", "ADMIN", "", true, nil, 200, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &productServiceDouble{}
			v := &categorySessionDouble{identity: sessions.Identity{UserID: 42, Role: tc.role}, sessionErr: tc.sessionErr}
			w := httptest.NewRecorder()
			newProductRouter(s, v).ServeHTTP(w, routerImageRequest(t, tc.method, tc.csrf, tc.cookie))
			calls := s.imageCalls + s.removeImageCalls
			if w.Code != tc.status || calls != tc.calls {
				t.Fatalf("status=%d calls=%d", w.Code, calls)
			}
			if tc.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatal("code auth image incorrect")
			}
		})
	}
}
