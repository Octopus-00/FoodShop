package orders

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestOrderConstantsMatchPostgreSQLEnums(t *testing.T) {
	tests := []struct {
		got  string
		want string
	}{
		{string(OrderStatusPending), "PENDING"},
		{string(OrderStatusValidated), "VALIDATED"},
		{string(OrderStatusPreparation), "PREPARATION"},
		{string(OrderStatusDelivery), "DELIVERY"},
		{string(OrderStatusDelivered), "DELIVERED"},
		{string(OrderStatusCancelled), "CANCELLED"},
		{string(PaymentModeInvoice), "INVOICE"},
		{string(PaymentModeDelivery), "DELIVERY"},
		{string(PaymentStatusPending), "PENDING"},
		{string(PaymentStatusPaid), "PAID"},
		{string(PaymentStatusOverdue), "OVERDUE"},
		{string(OrderEventPaymentReceived), "PAYMENT_RECEIVED"},
		{string(OrderEventPaymentSettledByCredit), "PAYMENT_SETTLED_BY_CREDIT"},
		{string(OrderEventCreated), "CREATED"},
		{string(OrderEventValidated), "VALIDATED"},
		{string(OrderEventPreparationStarted), "PREPARATION_STARTED"},
		{string(OrderEventDeliveryStarted), "DELIVERY_STARTED"},
		{string(OrderEventDelivered), "DELIVERED"},
		{string(OrderEventCancelled), "CANCELLED"},
		{string(OrderEventItemAdded), "ITEM_ADDED"},
		{string(OrderEventItemUpdated), "ITEM_UPDATED"},
		{string(OrderEventItemRemoved), "ITEM_REMOVED"},
	}
	for _, test := range tests {
		if test.got != test.want {
			t.Fatalf("constante=%q, attendue=%q", test.got, test.want)
		}
	}
}

func TestOrderEventTypeValidationRemainsClosed(t *testing.T) {
	valid := []OrderEventType{
		OrderEventCreated,
		OrderEventValidated,
		OrderEventPreparationStarted,
		OrderEventDeliveryStarted,
		OrderEventDelivered,
		OrderEventCancelled,
		OrderEventItemAdded,
		OrderEventItemUpdated,
		OrderEventItemRemoved,
		OrderEventPaymentReceived,
		OrderEventPaymentSettledByCredit,
	}
	for _, eventType := range valid {
		if !eventType.IsValid() {
			t.Fatalf("type d'événement valide refusé: %q", eventType)
		}
	}
	if OrderEventType("UNKNOWN").IsValid() {
		t.Fatal("un type d'événement arbitraire ne doit pas être accepté")
	}
}

func TestPersistentAndCreationModelsRemainDistinct(t *testing.T) {
	if reflect.TypeOf(Order{}) == reflect.TypeOf(CreateOrderRecord{}) {
		t.Fatal("Order et CreateOrderRecord doivent rester distincts")
	}
	if reflect.TypeOf(OrderItem{}) == reflect.TypeOf(CreateOrderItemRecord{}) {
		t.Fatal("OrderItem et CreateOrderItemRecord doivent rester distincts")
	}

	productID := int64(42)
	historical := OrderItem{ProductID: nil}
	creation := CreateOrderItemRecord{ProductID: productID}
	if historical.ProductID != nil || creation.ProductID != 42 {
		t.Fatalf("nullabilité Product incorrecte: historique=%v création=%d", historical.ProductID, creation.ProductID)
	}
}

func TestOrderConstructionAndNullableSnapshots(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	companyID := int64(7)
	name := "Entreprise Fixture"
	key := "fixture-key"
	exact := exactForTest(t, "24875")
	cents, err := RoundToCents(exact)
	if err != nil {
		t.Fatal(err)
	}
	var digest [32]byte
	digest[0] = 0x42

	order := Order{
		ID: 1, OrderNumber: "FS-20260906-ABC123", CustomerUserID: 2,
		CompanyID: &companyID, CreatedByUserID: 3, Status: OrderStatusPending,
		PaymentMode: PaymentModeInvoice, PaymentStatus: PaymentStatusPending,
		PlannedDeliveryDate: now, CustomerName: &name,
		DeliveryAddress: "Rue Test 1", DeliveryPostalCode: "1000",
		DeliveryLocality: "Test", DeliveryCountry: "CH", CreatedAt: now,
		UpdatedAt: now, IdempotencyKey: &key,
		IdempotencyRequestHash: NewOptionalIdempotencyHash(digest),
		TotalHTExact:           exact, TotalHT: cents, TotalVAT: Cents{}, TotalTTC: cents,
	}
	if order.CompanyID == nil || *order.CompanyID != 7 || order.CustomerNumber != nil || order.CustomerEmail != nil {
		t.Fatalf("nullabilité Order incorrecte: %+v", order)
	}
	if got, valid := order.IdempotencyRequestHash.Value(); !valid || got != digest {
		t.Fatalf("hash persistant incorrect: valid=%v got=%x", valid, got)
	}
}

func TestIdempotencyHashIsCopiedByValue(t *testing.T) {
	var source [32]byte
	source[0] = 1
	optional := NewOptionalIdempotencyHash(source)
	creation := CreateOrderRecord{IdempotencyRequestHash: source}
	source[0] = 2

	first, valid := optional.Value()
	if !valid || first[0] != 1 || creation.IdempotencyRequestHash[0] != 1 {
		t.Fatal("le hash a partagé une mutation de sa source")
	}
	first[0] = 3
	second, _ := optional.Value()
	if second[0] != 1 {
		t.Fatal("Value a exposé l'état interne du hash optionnel")
	}
	if _, valid := (OptionalIdempotencyHash{}).Value(); valid {
		t.Fatal("la valeur zéro doit représenter SQL NULL")
	}
}

func TestLockedStockCanRepresentZero(t *testing.T) {
	stock := LockedStock{ProductID: 9, Available: 0}
	if stock.Available != 0 {
		t.Fatalf("stock zéro non représentable: %d", stock.Available)
	}
}

func TestOrderErrorsRemainClassifiable(t *testing.T) {
	errorsToClassify := []error{
		ErrCustomerNotFound, ErrCompanyNotFound, ErrEmployeePermissionNotFound,
		ErrProductNotFound, ErrStockNotFound, ErrOrderNotFound, ErrOrderNumberConflict,
		ErrCustomerInactive, ErrCompanyInactive, ErrEmployeePermissionInactive,
		ErrInvalidCustomerRole, ErrProductInactive, ErrInsufficientStock,
		ErrIdempotencyConflict, ErrTooManyItems, ErrMinimumOrderAmount,
	}
	for _, target := range errorsToClassify {
		if !errors.Is(fmt.Errorf("wrapped: %w", target), target) {
			t.Fatalf("erreur non classifiable: %v", target)
		}
	}
}

func TestIdempotencyResultHasExclusiveCases(t *testing.T) {
	cases := []struct {
		result IdempotencyResult
		want   string
	}{
		{IdempotencyAbsent{}, "absent"},
		{IdempotencyMatch{Order: Order{ID: 12}}, "match"},
		{IdempotencyMismatch{ExistingOrderID: 13}, "mismatch"},
	}
	for _, test := range cases {
		got := ""
		switch result := test.result.(type) {
		case IdempotencyAbsent:
			got = "absent"
		case IdempotencyMatch:
			got = "match"
			if result.Order.ID != 12 {
				t.Fatalf("Order du match=%d", result.Order.ID)
			}
		case IdempotencyMismatch:
			got = "mismatch"
			if result.ExistingOrderID != 13 {
				t.Fatalf("Order du mismatch=%d", result.ExistingOrderID)
			}
		default:
			t.Fatalf("cas d'idempotence inconnu: %T", result)
		}
		if got != test.want {
			t.Fatalf("cas=%s, attendu=%s", got, test.want)
		}
	}
}
