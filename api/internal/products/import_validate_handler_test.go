package products_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/products"
)

const validProductImportJSON = `{"schema_version":1,"exported_at":"2026-09-21T10:00:00Z","product_count":1,"products":[{"id":"1","reference":"P000001","expected_updated_at":"2026-09-21T09:00:00Z","name":"Produit","detail":null,"unit":"PIECE","unit_quantity":null,"unit_content_value":null,"unit_content_unit":null,"weight_kg":null,"origin":null,"tax_category_id":"1","minimum_stock":"0","publications":[{"customer_type":"INDIVIDUAL","category_id":"1","subcategory_id":"1","price_cents":100,"active":true}]}]}`

func TestProductImportValidateHandlerSuccessAndStatuses(t *testing.T) {
	for _, test := range []struct {
		name       string
		plan       products.ProductImportPlan
		wantStatus int
	}{
		{"valid", products.ProductImportPlan{Valid: true, Summary: products.ProductImportSummary{Total: 1, Unchanged: 1}, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{}}, 200},
		{"business", products.ProductImportPlan{Valid: false, Summary: products.ProductImportSummary{Total: 1}, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{{Path: "products[0].name", Code: "invalid_value", Message: "Valeur produit invalide."}}}, 422},
		{"stale_wins", products.ProductImportPlan{Valid: false, HasStale: true, Summary: products.ProductImportSummary{Total: 1, Updated: 1}, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{{Path: "products[0].expected_updated_at", Code: "stale_product", Message: "Le produit a été modifié entre-temps."}}}, 409},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &handlerService{importOut: test.plan}
			request := httptest.NewRequest(http.MethodPost, "/admin/products/import/validate", strings.NewReader(validProductImportJSON))
			request.Header.Set("Content-Type", "application/json; charset=utf-8")
			response := httptest.NewRecorder()
			products.NewHandler(service).ValidateImport(response, request)
			if response.Code != test.wantStatus || service.importCalls != 1 || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("status=%d calls=%d headers=%v body=%s", response.Code, service.importCalls, response.Header(), response.Body.String())
			}
			if test.name == "valid" && !strings.Contains(response.Body.String(), `"changes":[],"errors":[]`) {
				t.Fatalf("collections de réponse non canoniques: %s", response.Body.String())
			}
		})
	}
}

func TestProductImportValidateHandlerStrictTransport(t *testing.T) {
	cases := []struct {
		name, body, contentType, code string
		status                        int
	}{
		{"wrong_content_type", validProductImportJSON, "text/plain", "unsupported_media_type", 415},
		{"wrong_charset", validProductImportJSON, "application/json; charset=iso-8859-1", "unsupported_media_type", 415},
		{"schema_version", strings.Replace(validProductImportJSON, `"schema_version":1`, `"schema_version":2`, 1), "application/json", "unsupported_schema_version", 400},
		{"count", strings.Replace(validProductImportJSON, `"product_count":1`, `"product_count":2`, 1), "application/json", "invalid_request", 400},
		{"unknown_root", strings.Replace(validProductImportJSON, `"products":`, `"unknown":true,"products":`, 1), "application/json", "invalid_request", 400},
		{"unknown_product", strings.Replace(validProductImportJSON, `"name":"Produit"`, `"unknown":true,"name":"Produit"`, 1), "application/json", "invalid_request", 400},
		{"unknown_publication", strings.Replace(validProductImportJSON, `"active":true`, `"unknown":true,"active":true`, 1), "application/json", "invalid_request", 400},
		{"duplicate_recursive", strings.Replace(validProductImportJSON, `"active":true`, `"active":true,"active":false`, 1), "application/json", "invalid_request", 400},
		{"trailing", validProductImportJSON + `{}`, "application/json", "invalid_request", 400},
		{"noncanonical_id", strings.Replace(validProductImportJSON, `"id":"1"`, `"id":"01"`, 1), "application/json", "invalid_request", 400},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			service := &handlerService{}
			request := httptest.NewRequest(http.MethodPost, "/admin/products/import/validate", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			products.NewHandler(service).ValidateImport(response, request)
			if response.Code != test.status || service.importCalls != 0 || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, service.importCalls, response.Body.String())
			}
		})
	}
}

func TestProductImportValidateHandlerEightMiBBound(t *testing.T) {
	for _, test := range []struct {
		method, path string
		serve        func(*products.Handler, http.ResponseWriter, *http.Request)
	}{
		{http.MethodPost, "/admin/products/import/validate", (*products.Handler).ValidateImport},
		{http.MethodPut, "/admin/products/import", (*products.Handler).Import},
	} {
		request := httptest.NewRequest(test.method, test.path, strings.NewReader(strings.Repeat(" ", 8*1024*1024+1)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		service := &handlerService{}
		test.serve(products.NewHandler(service), response, request)
		if response.Code != http.StatusRequestEntityTooLarge || service.importCalls != 0 || !strings.Contains(response.Body.String(), `"code":"payload_too_large"`) {
			t.Fatalf("limite 8 MiB %s incorrecte: status=%d calls=%d", test.method, response.Code, service.importCalls)
		}
	}
}

func TestProductImportHandlerUsesSharedTransportAndResponse(t *testing.T) {
	service := &handlerService{importOut: products.ProductImportPlan{
		Valid: true, Summary: products.ProductImportSummary{Total: 1, Updated: 1},
		Changes: []products.ProductImportChange{{ID: "1", Reference: "P000001", Fields: []string{"name"}}},
		Errors:  []products.ProductImportError{},
	}}
	request := httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(validProductImportJSON))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	products.NewHandler(service).Import(response, request)
	if response.Code != http.StatusOK || service.importCalls != 1 || !strings.Contains(response.Body.String(), `"updated":1`) {
		t.Fatalf("import response incorrecte: status=%d calls=%d body=%s", response.Code, service.importCalls, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(strings.Replace(validProductImportJSON, `"name":"Produit"`, `"name":"Produit","extra":true`, 1)))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	products.NewHandler(service).Import(response, request)
	if response.Code != http.StatusBadRequest || service.importCalls != 1 {
		t.Fatalf("transport PUT non strict: status=%d calls=%d", response.Code, service.importCalls)
	}
}

func TestProductImportHandlerMapsSharedValidationStatuses(t *testing.T) {
	for _, test := range []struct {
		name   string
		plan   products.ProductImportPlan
		status int
	}{
		{"business", products.ProductImportPlan{Valid: false, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{{Code: "invalid_value"}}}, 422},
		{"stale", products.ProductImportPlan{Valid: false, HasStale: true, Changes: []products.ProductImportChange{}, Errors: []products.ProductImportError{{Code: "stale_product"}}}, 409},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &handlerService{importOut: test.plan}
			request := httptest.NewRequest(http.MethodPut, "/admin/products/import", strings.NewReader(validProductImportJSON))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			products.NewHandler(service).Import(response, request)
			if response.Code != test.status {
				t.Fatalf("status PUT=%d attendu=%d", response.Code, test.status)
			}
		})
	}
}
