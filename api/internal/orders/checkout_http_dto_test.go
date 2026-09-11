package orders

import (
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCheckoutRequestFromDTO(t *testing.T) {
	company := "50"
	dto := checkoutRequestDTO{CompanyID: &company, Items: []checkoutItemRequestDTO{
		{ProductID: "1", Quantity: "1.500"},
		{ProductID: "9223372036854775807", Quantity: " unchanged "},
	}}

	got, err := checkoutRequestFromDTO(dto, " key exactly ")
	if err != nil {
		t.Fatalf("checkoutRequestFromDTO: %v", err)
	}
	if got.IdempotencyKey != " key exactly " {
		t.Fatalf("idempotency key = %q", got.IdempotencyKey)
	}
	if got.CompanyID == nil || *got.CompanyID != 50 {
		t.Fatalf("company id = %v", got.CompanyID)
	}
	wantItems := []CheckoutItemRequest{
		{ProductID: 1, Quantity: "1.500"},
		{ProductID: 9223372036854775807, Quantity: " unchanged "},
	}
	if !reflect.DeepEqual(got.Items, wantItems) {
		t.Fatalf("items = %#v, want %#v", got.Items, wantItems)
	}

	company = "51"
	dto.Items[0].Quantity = "2.000"
	if *got.CompanyID != 50 || got.Items[0].Quantity != "1.500" {
		t.Fatal("conversion aliases request DTO storage")
	}
}

func TestCheckoutRequestFromDTONilCompanyAndEmptyItems(t *testing.T) {
	got, err := checkoutRequestFromDTO(checkoutRequestDTO{}, "key")
	if err != nil {
		t.Fatalf("checkoutRequestFromDTO: %v", err)
	}
	if got.CompanyID != nil {
		t.Fatalf("company id = %v, want nil", got.CompanyID)
	}
	if got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("items = %#v, want non-nil empty slice", got.Items)
	}
}

func TestCheckoutRequestFromDTORejectsNonCanonicalIDs(t *testing.T) {
	invalid := []string{"", "0", "00", "01", "-1", "+1", " 1", "1 ", "1.0", "1e3", "9223372036854775808", "１", "a"}
	for _, value := range invalid {
		t.Run(value, func(t *testing.T) {
			_, err := checkoutRequestFromDTO(checkoutRequestDTO{Items: []checkoutItemRequestDTO{{ProductID: value}}}, "key")
			if !errors.Is(err, errInvalidCheckoutHTTPID) {
				t.Fatalf("error = %v, want errInvalidCheckoutHTTPID", err)
			}
		})
	}

	t.Run("company", func(t *testing.T) {
		invalidCompany := "01"
		_, err := checkoutRequestFromDTO(checkoutRequestDTO{CompanyID: &invalidCompany}, "key")
		if !errors.Is(err, errInvalidCheckoutHTTPID) {
			t.Fatalf("error = %v, want errInvalidCheckoutHTTPID", err)
		}
	})
}

func TestCheckoutResponseFromOrderDetailExactJSON(t *testing.T) {
	companyID, productID, actorID := int64(50), int64(70), int64(12)
	number, name := "C-42", "Entreprise Exemple"
	detailText := "Snapshot détail"
	origin := "CH"
	quantity := mustCheckoutHTTPQuantity(t, "1.500")
	vat := mustCheckoutHTTPVATRate(t, "8.10")
	lineExact, err := ExactLineAmount(quantity, UnitPriceCents(199))
	if err != nil {
		t.Fatalf("ExactLineAmount: %v", err)
	}
	lineTotal := mustCheckoutHTTPCents(t, "299")
	totalExact := mustCheckoutHTTPExactAmount(t, "9007199254740993123000")
	totalHT := mustCheckoutHTTPCents(t, "9007199254740993123")
	totalVAT := mustCheckoutHTTPCents(t, "123")
	totalTTC := mustCheckoutHTTPCents(t, "9007199254740993246")
	createdAt := time.Date(2026, 9, 6, 22, 30, 0, 123456789, time.FixedZone("CEST", 2*60*60))
	updatedAt := createdAt.Add(time.Minute)

	detail := OrderDetail{
		Order: Order{
			ID: 42, OrderNumber: "FS-2026-42", CustomerUserID: 11, CompanyID: &companyID,
			CreatedByUserID: 12, Status: OrderStatusPending, PaymentMode: PaymentModeInvoice,
			PaymentStatus: PaymentStatusPending, PlannedDeliveryDate: time.Date(2026, 9, 8, 0, 0, 0, 0, time.FixedZone("CEST", 2*60*60)),
			CustomerNumber: &number, CustomerName: &name, DeliveryAddress: "Rue Exemple 1",
			DeliveryPostalCode: "1000", DeliveryLocality: "Lausanne", DeliveryCountry: "CH",
			CreatedAt: createdAt, UpdatedAt: updatedAt, TotalHTExact: totalExact,
			TotalHT: totalHT, TotalVAT: totalVAT, CashRounding: 0, TotalTTC: totalTTC,
			TTCRoundingPolicy: TTCRoundingPolicyCent,
		},
		Items: []OrderItem{
			{ID: 100, ProductID: &productID, ProductReference: "REF-1", ProductName: "Produit", ProductDetail: &detailText,
				Quantity: quantity, UnitPrice: UnitPriceCents(199), LineTotal: lineTotal, CreatedAt: createdAt,
				ProductOrigin: &origin, ProductUnit: "KG", VATRate: vat, LineHTExact: lineExact},
			{ID: 101, ProductReference: "OLD", ProductName: "Historique", Quantity: quantity,
				UnitPrice: UnitPriceCents(199), LineTotal: lineTotal, CreatedAt: createdAt,
				ProductUnit: "KG", VATRate: vat, LineHTExact: lineExact},
		},
		Events: []OrderEvent{
			{ID: 200, EventType: OrderEventCreated, CreatedByUserID: &actorID, CreatedAt: createdAt},
			{ID: 201, EventType: OrderEventValidated, CreatedAt: updatedAt},
		},
	}

	got := checkoutResponseFromOrderDetail(detail)
	if got.Order.ID != "42" || got.Order.CustomerUserID != "11" || got.Order.CreatedByUserID != "12" {
		t.Fatalf("order IDs were not encoded as decimal strings: %#v", got.Order)
	}
	if got.Order.CompanyID == nil || *got.Order.CompanyID != "50" {
		t.Fatalf("company id = %v", got.Order.CompanyID)
	}
	if got.Order.PlannedDeliveryDate != "2026-09-08" {
		t.Fatalf("planned delivery date = %q", got.Order.PlannedDeliveryDate)
	}
	if got.Order.CreatedAt != "2026-09-06T20:30:00.123456789Z" {
		t.Fatalf("created at = %q", got.Order.CreatedAt)
	}
	if got.Order.Totals.TotalHTExactCents != "9007199254740993123.000" || got.Order.Totals.TotalHTCents != "9007199254740993123" ||
		got.Order.Totals.CashRoundingCents != "0" || got.Order.Totals.TTCRoundingPolicy != "CENT" {
		t.Fatalf("totals = %#v", got.Order.Totals)
	}
	if got.Items[0].Quantity != "1.500" || got.Items[0].UnitPriceCents != 199 || got.Items[0].VATRate != "8.10" || got.Items[0].LineHTExactCents != "298.500" {
		t.Fatalf("first item = %#v", got.Items[0])
	}
	if got.Items[1].ProductID != nil || got.Items[1].ProductDetail != nil || got.Items[1].ProductOrigin != nil {
		t.Fatalf("nullable item = %#v", got.Items[1])
	}
	if got.Events[0].CreatedByUserID == nil || *got.Events[0].CreatedByUserID != "12" || got.Events[1].CreatedByUserID != nil {
		t.Fatalf("events = %#v", got.Events)
	}

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	jsonText := string(encoded)
	checks := []string{
		`"id":"42"`, `"company_id":"50"`, `"product_id":null`, `"quantity":"1.500"`,
		`"unit_price_cents":199`, `"vat_rate":"8.10"`, `"total_ht_cents":"9007199254740993123"`,
		`"cash_rounding_cents":"0"`, `"total_ttc_rounding_policy":"CENT"`,
		`"planned_delivery_date":"2026-09-08"`, `"created_by_user_id":null`,
	}
	for _, check := range checks {
		if !strings.Contains(jsonText, check) {
			t.Errorf("JSON %s does not contain %s", jsonText, check)
		}
	}
	if strings.Contains(jsonText, "idempotency") || strings.Contains(jsonText, "milliCents") || strings.Contains(jsonText, "value") {
		t.Fatalf("JSON exposes a private field: %s", jsonText)
	}

	*got.Order.CompanyID = "999"
	*got.Items[0].ProductID = "999"
	*got.Items[0].ProductDetail = "changed"
	*got.Events[0].CreatedByUserID = "999"
	if companyID != 50 || productID != 70 || detailText != "Snapshot détail" || actorID != 12 {
		t.Fatal("response DTO aliases OrderDetail pointer storage")
	}
}

func TestCheckoutResponseFromOrderDetailPreservesNullsAndEmptyArrays(t *testing.T) {
	got := checkoutResponseFromOrderDetail(OrderDetail{})
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	jsonText := string(encoded)
	for _, check := range []string{`"company_id":null`, `"number":null`, `"email":null`, `"phone":null`, `"items":[]`, `"events":[]`} {
		if !strings.Contains(jsonText, check) {
			t.Errorf("JSON %s does not contain %s", jsonText, check)
		}
	}
}

func mustCheckoutHTTPQuantity(t *testing.T, value string) Quantity {
	t.Helper()
	quantity, err := ParseQuantity(value)
	if err != nil {
		t.Fatalf("ParseQuantity(%q): %v", value, err)
	}
	return quantity
}

func mustCheckoutHTTPVATRate(t *testing.T, value string) VATRate {
	t.Helper()
	rate, err := ParseVATRate(value)
	if err != nil {
		t.Fatalf("ParseVATRate(%q): %v", value, err)
	}
	return rate
}

func mustCheckoutHTTPCents(t *testing.T, value string) Cents {
	t.Helper()
	integer, ok := new(big.Int).SetString(value, 10)
	if !ok {
		t.Fatalf("invalid test cents %q", value)
	}
	amount, err := newCents(integer)
	if err != nil {
		t.Fatalf("newCents(%q): %v", value, err)
	}
	return amount
}

func mustCheckoutHTTPExactAmount(t *testing.T, milliCents string) ExactAmount {
	t.Helper()
	integer, ok := new(big.Int).SetString(milliCents, 10)
	if !ok {
		t.Fatalf("invalid test exact amount %q", milliCents)
	}
	amount, err := newExactAmount(integer, maxTotalMilliCents)
	if err != nil {
		t.Fatalf("newExactAmount(%q): %v", milliCents, err)
	}
	return amount
}
