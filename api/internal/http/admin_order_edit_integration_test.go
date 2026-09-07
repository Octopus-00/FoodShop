package http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type adminEditE2EResponse struct {
	UpdatedAt string `json:"updated_at"`
	Items     []struct {
		ID        string  `json:"id"`
		ProductID *string `json:"product_id"`
		Quantity  string  `json:"quantity"`
	} `json:"items"`
	Events []struct {
		EventType string `json:"event_type"`
	} `json:"events"`
}

func TestAdminOrderEditHTTPPostgreSQLEndToEnd(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	created := fixture.post(t, fixture.individual, fixture.key("admin-edit-smoke"), fixture.body(nil, fixture.product, "2"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)
	var originalItemID, productB int64
	var expected time.Time
	fixture.scan(t, `SELECT id FROM order_items WHERE order_id=$1`, &originalItemID, orderID)
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &expected, orderID)
	fixture.scan(t, `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
        SELECT $1,'Produit Admin B',category_id,subcategory_id,500,'PIECE',tax_category_id,0,TRUE
        FROM products WHERE id=$2 RETURNING id`, &productB, fixture.key("product-b"), fixture.product)
	fixture.exec(t, `INSERT INTO stocks(product_id,quantity) VALUES($1,10)`, productB)
	t.Cleanup(func() {
		fixture.exec(t, `DELETE FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, orderID)
		fixture.exec(t, `DELETE FROM invoices WHERE order_id=$1`, orderID)
		fixture.exec(t, `DELETE FROM orders WHERE id=$1`, orderID)
		fixture.exec(t, `DELETE FROM products WHERE id=$1`, productB)
	})

	updated := adminEditRequest(t, fixture, http.MethodPatch, "/admin/orders/"+created.Order.ID+"/items/"+idText(originalItemID),
		`{"quantity":"5","expected_updated_at":"`+expected.UTC().Format(time.RFC3339Nano)+`"}`)
	added := adminEditRequest(t, fixture, http.MethodPost, "/admin/orders/"+created.Order.ID+"/items",
		`{"product_id":"`+idText(productB)+`","quantity":"3","expected_updated_at":"`+updated.UpdatedAt+`"}`)
	if len(added.Items) != 2 || added.Events[len(added.Events)-2].EventType != "ITEM_UPDATED" || added.Events[len(added.Events)-1].EventType != "ITEM_ADDED" {
		t.Fatalf("response=%+v", added)
	}
	var stockA, stockB string
	var movements int
	fixture.scan(t, `SELECT quantity::text FROM stocks WHERE product_id=$1`, &stockA, fixture.product)
	fixture.scan(t, `SELECT quantity::text FROM stocks WHERE product_id=$1`, &stockB, productB)
	fixture.scan(t, `SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)`, &movements, orderID)
	if stockA != "10.000" || stockB != "10.000" || movements != 0 {
		t.Fatalf("pending stock=%s/%s movements=%d", stockA, stockB, movements)
	}

	validation := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/validate", "")
	if validation.Code != http.StatusNoContent {
		t.Fatalf("validate=%d %s", validation.Code, validation.Body.String())
	}
	var saleA, saleB string
	fixture.scan(t, `SELECT quantity::text FROM stock_movements WHERE order_item_id=$1 AND movement_type='SALE'`, &saleA, originalItemID)
	fixture.scan(t, `SELECT m.quantity::text FROM stock_movements m JOIN order_items i ON i.id=m.order_item_id WHERE i.order_id=$1 AND i.product_id=$2`, &saleB, orderID, productB)
	if saleA != "5.000" || saleB != "3.000" {
		t.Fatalf("sales=%s/%s", saleA, saleB)
	}
	invoice := fixture.adminRead("/admin/orders/" + created.Order.ID + "/invoice")
	if invoice.Code != http.StatusOK || strings.Contains(invoice.Body.String(), "pdf_path") || !strings.Contains(invoice.Body.String(), `"has_pdf":false`) {
		t.Fatalf("invoice=%d %s", invoice.Code, invoice.Body.String())
	}
}

func adminEditRequest(t *testing.T, fixture *checkoutE2EFixture, method, path, body string) adminEditE2EResponse {
	t.Helper()
	response := fixture.adminMutation(method, path, body)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var decoded adminEditE2EResponse
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func (fixture *checkoutE2EFixture) adminMutation(method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	session := fixture.sessions[fixture.admin]
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: session.Token})
	request.Header.Set("X-CSRF-Token", session.CSRFToken)
	response := httptest.NewRecorder()
	fixture.router.ServeHTTP(response, request)
	return response
}

func (fixture *checkoutE2EFixture) adminRead(path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: fixture.sessions[fixture.admin].Token})
	response := httptest.NewRecorder()
	fixture.router.ServeHTTP(response, request)
	return response
}
