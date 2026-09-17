package orders

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func TestClientOrderQueryStrictness(t *testing.T) {
	for _, target := range []string{"", "page=1", "limit=40", "page=2&limit=20"} {
		if _, ok := parseClientOrderQuery(target); !ok {
			t.Fatalf("valid query rejected: %q", target)
		}
	}
	for _, target := range []string{"page=0", "page=-1", "page=01", "limit=0", "limit=101", "page=abc", "limit=abc", "page=1&page=2", "foo=bar"} {
		if _, ok := parseClientOrderQuery(target); ok {
			t.Fatalf("invalid query accepted: %q", target)
		}
	}
}

func TestClientOrderDetailDTOExactAndPrivate(t *testing.T) {
	now := time.Date(2026, 9, 8, 10, 0, 0, 0, time.UTC)
	quantity, _ := ParseQuantity("0.125")
	packageQuantity, _ := ParseQuantity("2.000")
	vatRate, _ := ParseVATRate("8.10")
	exact, _ := parsePersistedExactAmount("1.000", maxTotalMilliCents)
	cent, _ := parsePersistedCents("1")
	name := "Snapshot Company"
	weight := "1.500"
	dto := clientOrderDetailFromDomain(ClientOrderDetail{
		Order: Order{ID: math.MaxInt64, CustomerUserID: 2, CreatedByUserID: 3, OrderNumber: "FS-20260908-ABC123", Status: OrderStatusCancelled, PaymentMode: PaymentModeInvoice, PaymentStatus: PaymentStatusPending, PlannedDeliveryDate: now, CustomerName: &name, DeliveryAddress: "Rue 1", DeliveryPostalCode: "1000", DeliveryLocality: "Lausanne", DeliveryCountry: "CH", CreatedAt: now, TotalHTExact: exact, TotalHT: cent, TotalVAT: cent, CashRounding: 0, TotalTTC: cent, TTCRoundingPolicy: TTCRoundingPolicyCent},
		Items: []OrderItem{
			{ID: 99, ProductID: nil, ProductReference: "OLD", ProductName: "Produit supprimé", ProductUnit: "KG", Quantity: quantity, UnitPrice: 1, VATRate: vatRate, LineHTExact: exact, LineTotal: cent, PricingModel: LinePricingModelLegacy},
			{ID: 100, ProductID: nil, ProductReference: "NEW", ProductName: "Ail", ProductUnit: "KG", Quantity: packageQuantity, UnitPrice: 3500, VATRate: vatRate, LineHTExact: exact, LineTotal: cent, PricingModel: LinePricingModelPackageV2, PackageWeightKG: &weight},
		},
		Events: []PublicOrderEvent{{EventType: OrderEventCreated, CreatedAt: now}, {EventType: OrderEventCancelled, CreatedAt: now}},
	})
	encoded := mustJSON(t, dto)
	for _, expected := range []string{`"id":"9223372036854775807"`, `"quantity":"0.125"`, `"pricing_model":"LEGACY"`, `"package_weight_kg":null`, `"pricing_model":"PACKAGE_V2"`, `"package_weight_kg":"1.500"`, `"cash_rounding_cents":"0"`, `"total_ttc_cents":"1"`, `"total_ttc_rounding_policy":"CENT"`, `"event_type":"CANCELLED"`} {
		if !strings.Contains(encoded, expected) {
			t.Fatalf("missing %s in %s", expected, encoded)
		}
	}
	for _, private := range []string{"customer_user_id", "created_by_user_id", "company_id", "actor_id", "order_item_id", "product_id", "planned_delivery_date"} {
		if strings.Contains(encoded, private) {
			t.Fatalf("private field %q leaked in %s", private, encoded)
		}
	}
}

func TestClientOrderSummaryDTOHidesPlannedDeliveryDate(t *testing.T) {
	dto := clientOrderSummaryFromDomain(ClientOrderSummary{
		ID:                  42,
		OrderNumber:         "FS-20260908-ABC123",
		CreatedAt:           time.Date(2026, 9, 8, 10, 0, 0, 0, time.UTC),
		PlannedDeliveryDate: time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC),
		Status:              OrderStatusPending,
		PaymentMode:         PaymentModeDelivery,
		PaymentStatus:       PaymentStatusPending,
	})
	encoded := mustJSON(t, dto)
	if strings.Contains(encoded, "planned_delivery_date") {
		t.Fatalf("planned delivery date leaked in %s", encoded)
	}
	for _, expected := range []string{`"order_number":"FS-20260908-ABC123"`, `"created_at":"2026-09-08T10:00:00Z"`, `"status":"PENDING"`, `"payment_mode":"DELIVERY"`} {
		if !strings.Contains(encoded, expected) {
			t.Fatalf("missing %s in %s", expected, encoded)
		}
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
