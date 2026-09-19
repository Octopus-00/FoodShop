package orders

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type adminReaderDouble struct {
	detail OrderDetail
	err    error
	id     int64
}

func (reader *adminReaderDouble) ListAdminOrders(context.Context, AdminOrderFilter) (AdminOrderPage, error) {
	return AdminOrderPage{}, nil
}
func (reader *adminReaderDouble) FindAdminOrderDetail(_ context.Context, id int64) (OrderDetail, error) {
	reader.id = id
	return reader.detail, reader.err
}

func TestGetAdminOrderExactJSON(t *testing.T) {
	now := time.Date(2026, 9, 7, 10, 0, 0, 123, time.UTC)
	quantity, _ := ParseQuantity("5.000")
	vat, _ := ParseVATRate("8.10")
	ht, _ := parsePersistedCents("9007199254740993")
	vatTotal, _ := parsePersistedCents("730000000000000")
	ttc, _ := parsePersistedCents("9737199254740993")
	exact, _ := parsePersistedExactAmount("9007199254740993.000", maxTotalMilliCents)
	lineExact, _ := parsePersistedExactAmount("995.000", maxLineMilliCents)
	line, _ := parsePersistedCents("995")
	name := "Client snapshot"
	companyID := int64(44)
	kind := OrderCustomerTypeCompany
	actor := int64(8)
	before, _ := ParseQuantity("2.000")
	after, _ := ParseQuantity("5.000")
	itemID, productID := int64(9007199254740993), int64(9007199254740994)
	itemAdded := &OrderEventItemChange{OrderItemID: itemID, ProductID: productID, ProductReference: "REF-SNAPSHOT", ProductName: "Produit snapshot", QuantityAfter: &before}
	itemUpdated := &OrderEventItemChange{OrderItemID: itemID, ProductID: productID, ProductReference: "REF-SNAPSHOT", ProductName: "Produit snapshot", QuantityBefore: &before, QuantityAfter: &after}
	itemRemoved := &OrderEventItemChange{OrderItemID: itemID, ProductID: productID, ProductReference: "REF-SNAPSHOT", ProductName: "Produit snapshot", QuantityBefore: &after}
	reader := &adminReaderDouble{detail: OrderDetail{Order: Order{ID: math.MaxInt64, OrderNumber: "FS-20260907-ABC123", CustomerUserID: 7, CompanyID: &companyID, CreatedByUserID: 8, CustomerType: &kind, Status: OrderStatusPending, PaymentMode: PaymentModeInvoice, PaymentStatus: PaymentStatusPending, PlannedDeliveryDate: now, CustomerName: &name, DeliveryAddress: "Rue 1", DeliveryPostalCode: "1000", DeliveryLocality: "Lausanne", DeliveryCountry: "CH", CreatedAt: now, UpdatedAt: now, TotalHTExact: exact, TotalHT: ht, TotalVAT: vatTotal, CashRounding: 0, TotalTTC: ttc, TTCRoundingPolicy: TTCRoundingPolicyCent}, Items: []OrderItem{{ID: 9, OrderID: math.MaxInt64, ProductReference: "REF", ProductName: "Produit", Quantity: quantity, ProductUnit: "KG", UnitPrice: 199, VATRate: vat, LineHTExact: lineExact, LineTotal: line, CreatedAt: now}}, Events: []OrderEvent{{ID: 10, OrderID: math.MaxInt64, EventType: OrderEventCreated, CreatedByUserID: &actor, CreatedAt: now}, {ID: 11, OrderID: math.MaxInt64, EventType: OrderEventItemAdded, CreatedByUserID: &actor, Item: itemAdded, CreatedAt: now}, {ID: 12, OrderID: math.MaxInt64, EventType: OrderEventItemUpdated, CreatedByUserID: &actor, Item: itemUpdated, CreatedAt: now}, {ID: 13, OrderID: math.MaxInt64, EventType: OrderEventItemRemoved, CreatedByUserID: &actor, Item: itemRemoved, CreatedAt: now}}}}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/9223372036854775807", nil)
	request.SetPathValue("id", "9223372036854775807")
	NewHandler(nil, reader).GetAdminOrder(response, request)
	body := response.Body.String()
	for _, expected := range []string{`"id":"9223372036854775807"`, `"quantity":"5.000"`, `"cash_rounding_cents":"0"`, `"total_ttc_cents":"9737199254740993"`, `"total_ttc_rounding_policy":"CENT"`, `"company_id":"44"`, `"events":[{`, `"event_type":"CREATED","created_by_user_id":"8","created_at":"2026-09-07T10:00:00.000000123Z","item":null`, `"event_type":"ITEM_ADDED"`, `"order_item_id":"9007199254740993"`, `"product_id":"9007199254740994"`, `"reference":"REF-SNAPSHOT"`, `"quantity_before":"2.000"`, `"quantity_after":"5.000"`, `"event_type":"ITEM_REMOVED"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("missing %s in %s", expected, body)
		}
	}
	if response.Code != 200 || reader.id != math.MaxInt64 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status/id/headers=%d/%d/%v", response.Code, reader.id, response.Header())
	}
}

func TestGetAdminOrderTransportsCreditSettlementEventAfterValidation(t *testing.T) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	kind := OrderCustomerTypeIndividual
	reader := &adminReaderDouble{detail: OrderDetail{
		Order: Order{ID: 42, OrderNumber: "FS-42", CustomerUserID: 7, CreatedByUserID: 7, CustomerType: &kind,
			Status: OrderStatusValidated, PaymentMode: PaymentModeInvoice, PaymentStatus: PaymentStatusPaid,
			PlannedDeliveryDate: now, DeliveryAddress: "Rue 1", DeliveryPostalCode: "1000",
			DeliveryLocality: "Lausanne", DeliveryCountry: "CH", CreatedAt: now, UpdatedAt: now,
			TTCRoundingPolicy: TTCRoundingPolicyCent},
		Events: []OrderEvent{
			{ID: 1, OrderID: 42, EventType: OrderEventValidated, CreatedAt: now},
			{ID: 2, OrderID: 42, EventType: OrderEventPaymentSettledByCredit, CreatedAt: now.Add(time.Microsecond)},
		},
	}}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/42", nil)
	request.SetPathValue("id", "42")
	NewHandler(nil, reader).GetAdminOrder(response, request)
	body := response.Body.String()
	validated := strings.Index(body, `"event_type":"VALIDATED"`)
	settled := strings.Index(body, `"event_type":"PAYMENT_SETTLED_BY_CREDIT"`)
	if response.Code != http.StatusOK || validated < 0 || settled <= validated {
		t.Fatalf("status=%d body=%s", response.Code, body)
	}
}

func TestGetAdminOrderErrors(t *testing.T) {
	for _, test := range []struct {
		name, id string
		err      error
		status   int
	}{{"zero", "0", nil, 400}, {"leading zero", "01", nil, 400}, {"sign", "+1", nil, 400}, {"text", "abc", nil, 400}, {"overflow", "9223372036854775808", nil, 400}, {"missing", "1", ErrOrderNotFound, 404}, {"internal", "1", errors.New("SENSITIVE SQL"), 500}} {
		t.Run(test.name, func(t *testing.T) {
			reader := &adminReaderDouble{err: test.err}
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/admin/orders/"+test.id, nil)
			request.SetPathValue("id", test.id)
			NewHandler(nil, reader).GetAdminOrder(response, request)
			if response.Code != test.status || strings.Contains(response.Body.String(), "SENSITIVE") {
				t.Fatalf("response=%d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestGetAdminOrderUsesHistoricalTypeAfterCompanyDeletionAndRejectsNull(t *testing.T) {
	kind := OrderCustomerTypeCompany
	reader := &adminReaderDouble{detail: OrderDetail{Order: Order{ID: 42, CustomerType: &kind}}}
	request := httptest.NewRequest(http.MethodGet, "/admin/orders/42", nil)
	request.SetPathValue("id", "42")
	response := httptest.NewRecorder()
	NewHandler(nil, reader).GetAdminOrder(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"customer_type":"COMPANY"`) ||
		!strings.Contains(response.Body.String(), `"company_id":null`) {
		t.Fatalf("deleted Company historical DTO=%d %s", response.Code, response.Body.String())
	}
	reader.detail.Order.CustomerType = nil
	response = httptest.NewRecorder()
	NewHandler(nil, reader).GetAdminOrder(response, request)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"code":"internal_error"`) ||
		strings.Contains(response.Body.String(), "customer_type") {
		t.Fatalf("NULL historical type public error=%d %s", response.Code, response.Body.String())
	}
}
