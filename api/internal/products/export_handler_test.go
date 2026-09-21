package products_test

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/products"
)

func TestProductExportHandlerDocumentAndExcludedFields(t *testing.T) {
	detail, quantity, content, contentUnit, weight, origin := "Détail", "1.25", "500", "G", "1.5", "CH"
	service := &handlerService{exportOut: []products.ExportProduct{{
		ID: 12, Reference: "P000012", ExpectedUpdatedAt: time.Date(2026, 9, 21, 10, 11, 12, 123456789, time.FixedZone("test", 2*60*60)),
		Name: "Ail", Detail: &detail, Unit: "KG", UnitQuantity: &quantity,
		UnitContentValue: &content, UnitContentUnit: &contentUnit, WeightKg: &weight,
		Origin: &origin, TaxCategoryID: 7, MinimumStock: "2.5",
		Publications: []products.ExportPublication{
			{Audience: catalogaudience.Individual, CategoryID: 2, SubcategoryID: 3, PriceCents: 3500, Active: true},
			{Audience: catalogaudience.Company, CategoryID: 4, SubcategoryID: 5, PriceCents: 3300, Active: false},
		},
	}, {
		ID: 13, Reference: "LEGACY-G", ExpectedUpdatedAt: time.Date(2026, 9, 20, 8, 0, 0, 0, time.UTC),
		Name: "Legacy", Unit: "G", TaxCategoryID: 8, MinimumStock: "0", Publications: []products.ExportPublication{},
	}}}
	w := httptest.NewRecorder()
	products.NewHandler(service).ExportAdmin(w, httptest.NewRequest(http.MethodGet, "/admin/products/export", nil))
	if w.Code != http.StatusOK || service.exportCalls != 1 {
		t.Fatalf("export status=%d calls=%d body=%s", w.Code, service.exportCalls, w.Body.String())
	}
	if w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers JSON/cache incorrects: %v", w.Header())
	}
	_, disposition, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	if err != nil || !strings.HasPrefix(disposition["filename"], "foodshop-products-") || !strings.HasSuffix(disposition["filename"], ".json") {
		t.Fatalf("Content-Disposition invalide: %q err=%v", w.Header().Get("Content-Disposition"), err)
	}
	var document map[string]any
	if err = json.Unmarshal(w.Body.Bytes(), &document); err != nil {
		t.Fatalf("JSON export illisible: %v", err)
	}
	if document["schema_version"] != float64(1) || document["product_count"] != float64(2) {
		t.Fatalf("racine export incorrecte: %#v", document)
	}
	assertJSONKeys(t, document, "schema_version", "exported_at", "product_count", "products")
	exportedAt, err := time.Parse(time.RFC3339Nano, document["exported_at"].(string))
	if err != nil || disposition["filename"] != "foodshop-products-"+exportedAt.UTC().Format("2006-01-02")+".json" {
		t.Fatalf("date export/filename incohérente: %v %q", err, disposition["filename"])
	}
	items := document["products"].([]any)
	first := items[0].(map[string]any)
	assertJSONKeys(t, first, "id", "reference", "expected_updated_at", "name", "detail", "unit", "unit_quantity", "unit_content_value", "unit_content_unit", "weight_kg", "origin", "tax_category_id", "minimum_stock", "publications")
	if first["id"] != "12" || first["reference"] != "P000012" || first["expected_updated_at"] != "2026-09-21T08:11:12.123456789Z" ||
		first["unit_quantity"] != "1.25" || first["weight_kg"] != "1.5" || first["minimum_stock"] != "2.5" || first["tax_category_id"] != "7" {
		t.Fatalf("champs importables incorrects: %#v", first)
	}
	publications := first["publications"].([]any)
	if len(publications) != 2 || publications[0].(map[string]any)["customer_type"] != "INDIVIDUAL" || publications[1].(map[string]any)["customer_type"] != "COMPANY" {
		t.Fatalf("publications incorrectes: %#v", publications)
	}
	assertJSONKeys(t, publications[0].(map[string]any), "customer_type", "category_id", "subcategory_id", "price_cents", "active")
	second := items[1].(map[string]any)
	if second["unit"] != "G" || second["detail"] != nil || second["unit_quantity"] != nil || second["publications"] == nil || len(second["publications"].([]any)) != 0 {
		t.Fatalf("legacy/null/zero publication incorrect: %#v", second)
	}
	forbidden := []string{"current_stock", "stock_quantity", "image_path", "image_url", "has_custom_image", "tax_category_name", "tax_rate", "category_name", "subcategory_name", "created_at", "active", "price_cents", "category_id", "subcategory_id", "promotion_exists", "promotion_status", "critical"}
	for _, field := range forbidden {
		if _, exists := first[field]; exists {
			t.Fatalf("champ Product exclu présent: %s", field)
		}
	}
	for _, field := range []string{"id", "created_at", "updated_at"} {
		if _, exists := publications[0].(map[string]any)[field]; exists {
			t.Fatalf("champ Publication exclu présent: %s", field)
		}
	}
}

func assertJSONKeys(t *testing.T, object map[string]any, expected ...string) {
	t.Helper()
	if len(object) != len(expected) {
		t.Fatalf("nombre de champs JSON=%d attendu=%d objet=%#v", len(object), len(expected), object)
	}
	for _, key := range expected {
		if _, exists := object[key]; !exists {
			t.Fatalf("champ JSON attendu absent: %s", key)
		}
	}
}

func TestProductExportHandlerEmptyAndFailure(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		service := &handlerService{exportOut: []products.ExportProduct{}}
		w := httptest.NewRecorder()
		products.NewHandler(service).ExportAdmin(w, httptest.NewRequest(http.MethodGet, "/admin/products/export", nil))
		var document struct {
			SchemaVersion int                      `json:"schema_version"`
			ExportedAt    string                   `json:"exported_at"`
			ProductCount  int                      `json:"product_count"`
			Products      []map[string]interface{} `json:"products"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &document); err != nil || w.Code != http.StatusOK || document.SchemaVersion != 1 || document.ProductCount != 0 || document.Products == nil || len(document.Products) != 0 {
			t.Fatalf("export vide incorrect: status=%d document=%+v err=%v", w.Code, document, err)
		}
		if _, err := time.Parse(time.RFC3339Nano, document.ExportedAt); err != nil {
			t.Fatalf("exported_at invalide: %v", err)
		}
	})
	t.Run("failure before download", func(t *testing.T) {
		service := &handlerService{exportErr: errors.New("sensitive database detail")}
		w := httptest.NewRecorder()
		products.NewHandler(service).ExportAdmin(w, httptest.NewRequest(http.MethodGet, "/admin/products/export", nil))
		if w.Code != http.StatusInternalServerError || w.Header().Get("Content-Disposition") != "" || strings.Contains(w.Body.String(), "sensitive") {
			t.Fatalf("erreur export non neutre: status=%d headers=%v body=%s", w.Code, w.Header(), w.Body.String())
		}
	})
}
