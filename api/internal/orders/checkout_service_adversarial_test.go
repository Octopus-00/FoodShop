package orders

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCheckoutServiceRejectsEveryInvalidRequestBeforeClockAndTransaction(t *testing.T) {
	validIdentity := CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}
	tooMany := make([]CheckoutItemRequest, maxCheckoutItems+1)
	for index := range tooMany {
		tooMany[index] = CheckoutItemRequest{ProductID: int64(index + 1), Quantity: "1.000"}
	}
	invalidCompany := int64(0)
	tests := []struct {
		name     string
		identity CheckoutIdentity
		request  CheckoutRequest
		want     error
	}{
		{"identity", CheckoutIdentity{}, validServiceRequest(), ErrInvalidCheckoutIdentity},
		{"idempotency_empty", validIdentity, CheckoutRequest{Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}}}, ErrInvalidIdempotencyKey},
		{"idempotency_whitespace", validIdentity, CheckoutRequest{IdempotencyKey: " key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}}}, ErrInvalidIdempotencyKey},
		{"idempotency_too_long", validIdentity, CheckoutRequest{IdempotencyKey: strings.Repeat("a", 129), Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}}}, ErrInvalidIdempotencyKey},
		{"empty_items", validIdentity, CheckoutRequest{IdempotencyKey: "key"}, ErrEmptyOrderItems},
		{"too_many_items", validIdentity, CheckoutRequest{IdempotencyKey: "key", Items: tooMany}, ErrTooManyItems},
		{"invalid_company", validIdentity, CheckoutRequest{IdempotencyKey: "key", CompanyID: &invalidCompany, Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}}}, ErrInvalidCheckoutCompany},
		{"invalid_product", validIdentity, CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 0, Quantity: "1"}}}, ErrInvalidProductID},
		{"duplicate_product", validIdentity, CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}, {ProductID: 1, Quantity: "2"}}}, ErrDuplicateCheckoutProduct},
		{"invalid_quantity", validIdentity, CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "0"}}}, ErrNonPositiveQuantity},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &checkoutServiceRunnerDouble{}
			clockCalls := 0
			service := newCheckoutService(runner, &checkoutServiceNumberDouble{}, func() time.Time {
				clockCalls++
				return time.Now()
			})
			_, err := service.Checkout(context.Background(), test.identity, test.request)
			if !errors.Is(err, test.want) || runner.calls != 0 || clockCalls != 0 {
				t.Fatalf("err=%v attendue=%v tx=%d clock=%d", err, test.want, runner.calls, clockCalls)
			}
		})
	}
}

func TestCheckoutServiceHistoricalResultIsAbsoluteForEveryCustomerRoute(t *testing.T) {
	companyID := int64(21)
	for _, resultCase := range []struct {
		name   string
		result IdempotencyResult
		want   error
	}{
		{"match", IdempotencyMatch{Order: Order{ID: 44}}, nil},
		{"mismatch", IdempotencyMismatch{ExistingOrderID: 44}, ErrIdempotencyConflict},
	} {
		for _, route := range []struct {
			name     string
			identity CheckoutIdentity
			company  *int64
			store    func(*testing.T) *checkoutServiceStoreDouble
		}{
			{"individual", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, validCheckoutServiceStore},
			{"company_inactive", companyIdentity(), nil, func(t *testing.T) *checkoutServiceStoreDouble {
				store := validCheckoutServiceStore(t)
				store.retry.company.Company.Active = false
				store.retry.company.MainAccount.Active = false
				return store
			}},
			{"employee_inactive", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, func(t *testing.T) *checkoutServiceStoreDouble {
				store := validCheckoutServiceStore(t)
				store.retry.employee.Employee.Active = false
				store.retry.employee.Company.Active = false
				store.retry.employee.Permission.Active = false
				store.retry.employee.MainAccount.Active = false
				return store
			}},
		} {
			t.Run(resultCase.name+"_"+route.name, func(t *testing.T) {
				store := route.store(t)
				store.retry.find = resultCase.result
				store.retry.detail = OrderDetail{Order: Order{ID: 44}}
				runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
				numbers := &checkoutServiceNumberDouble{}
				detail, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), route.identity, serviceRequest(route.company))
				if !errors.Is(err, resultCase.want) || (resultCase.want == nil && detail.Order.ID != 44) {
					t.Fatalf("detail=%+v err=%v attendue=%v", detail, err, resultCase.want)
				}
				if runner.calls != 1 || numbers.calls != 0 || containsAnyString(store.calls, "schedule", "products", "stocks", "delivery", "order", "items", "event") {
					t.Fatalf("pipeline de création lancé: tx=%d calls=%v numbers=%d", runner.calls, store.calls, numbers.calls)
				}
			})
		}
	}
}

func TestCheckoutServiceCustomerFailuresStopBeforePricing(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		company  *int64
		change   func(*checkoutServiceStoreDouble)
		want     error
	}{
		{"individual_address", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, func(store *checkoutServiceStoreDouble) { store.retry.individual.User.Address = nil }, ErrIncompleteDeliveryAddress},
		{"company_address", companyIdentity(), nil, func(store *checkoutServiceStoreDouble) { store.retry.company.Company.Address = " " }, ErrIncompleteDeliveryAddress},
		{"employee_permission_deleted", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, func(store *checkoutServiceStoreDouble) { store.retry.resolveErr = ErrEmployeePermissionNotFound }, ErrEmployeePermissionNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validCheckoutServiceStore(t)
			test.change(store)
			runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
			numbers := &checkoutServiceNumberDouble{}
			_, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), test.identity, serviceRequest(test.company))
			if !errors.Is(err, test.want) || containsAnyString(store.calls, "schedule", "products", "stocks", "delivery", "order") || numbers.calls != 0 {
				t.Fatalf("err=%v attendue=%v calls=%v numbers=%d", err, test.want, store.calls, numbers.calls)
			}
		})
	}
}

func TestCheckoutServicePersistsEveryCalculatedFieldInOrder(t *testing.T) {
	logicalNow := time.Date(2026, 9, 7, 9, 0, 0, 0, mustDeliveryLocation(t, "Europe/Zurich"))
	detailText, origin := "détail historique", "CH"
	store := validCheckoutServiceStore(t)
	store.order = Order{ID: 91}
	store.retry.detail = OrderDetail{Order: Order{ID: 91}}
	weight := "1.000"
	store.products = []LockedProduct{
		{ID: 2, Reference: "REF-2", Name: "Deux", Detail: &detailText, Origin: &origin, Unit: "KG", WeightKG: &weight, Active: true, NormalPrice: 1000, VATRate: mustPricingVAT(t, "8.10")},
		{ID: 7, Reference: "REF-7", Name: "Sept", Unit: "PIECE", Active: true, NormalPrice: 3000, VATRate: mustPricingVAT(t, "2.60")},
	}
	store.stocks = []LockedStock{{ProductID: 2, Available: 1000}, {ProductID: 7, Available: 1000}}
	request := CheckoutRequest{IdempotencyKey: "all-fields", Items: []CheckoutItemRequest{
		{ProductID: 7, Quantity: "1.000"}, {ProductID: 2, Quantity: "1.000"},
	}}
	runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
	numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-ALL"}, hook: func() { store.calls = append(store.calls, "number") }}
	_, err := newCheckoutService(runner, numbers, func() time.Time { return logicalNow }).Checkout(context.Background(), companyIdentity(), request)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ValidateCheckoutRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	wantHash, err := CanonicalCheckoutHash(store.orderRecord.Customer.CompanyID, checkoutItemIdentities(parsed.Items))
	if err != nil {
		t.Fatal(err)
	}
	record := store.orderRecord
	if record.OrderNumber != "FS-ALL" || record.Status != OrderStatusPending || record.PaymentStatus != PaymentStatusPending ||
		record.Customer.CustomerUserID != 12 || record.Customer.CreatedByUserID != 12 || record.Customer.CompanyID == nil || *record.Customer.CompanyID != 21 ||
		record.Customer.PaymentMode != PaymentModeInvoice || record.Customer.DeliveryAddress != " Rue société 2 " ||
		record.IdempotencyKey != "all-fields" || record.IdempotencyRequestHash != wantHash ||
		record.PlannedDeliveryDate.Format("2006-01-02") != "2026-09-08" ||
		record.TotalHTExact.PostgreSQLString() != "4000.000" || record.TotalHT.PostgreSQLString() != "4000" ||
		record.TotalVAT.PostgreSQLString() != "159" || record.CashRounding != 1 ||
		record.TotalTTC.PostgreSQLString() != "4160" || record.TTCRoundingPolicy != TTCRoundingPolicyCash005 {
		t.Fatalf("CreateOrderRecord incomplet: %+v", record)
	}
	if store.orderIDForItems != 91 || store.orderIDForEvent != 91 || store.eventActor != 12 || len(store.itemRecords) != 2 {
		t.Fatalf("liens de persistance incorrects: itemsOrder=%d eventOrder=%d actor=%d items=%+v", store.orderIDForItems, store.orderIDForEvent, store.eventActor, store.itemRecords)
	}
	first, second := store.itemRecords[0], store.itemRecords[1]
	if first.ProductID != 2 || first.ProductReference != "REF-2" || first.ProductName != "Deux" || first.ProductDetail == nil || *first.ProductDetail != detailText ||
		first.ProductOrigin == nil || *first.ProductOrigin != origin || first.ProductUnit != "KG" || first.Quantity.PostgreSQLString() != "1.000" ||
		first.UnitPrice != 1000 || first.VATRate.PostgreSQLString() != "8.10" || first.LineHTExact.PostgreSQLString() != "1000.000" || first.LineTotal.PostgreSQLString() != "1000" ||
		second.ProductID != 7 || second.ProductReference != "REF-7" || second.ProductName != "Sept" || second.ProductDetail != nil || second.ProductOrigin != nil ||
		second.ProductUnit != "PIECE" || second.Quantity.PostgreSQLString() != "1.000" || second.UnitPrice != 3000 || second.VATRate.PostgreSQLString() != "2.60" ||
		second.LineHTExact.PostgreSQLString() != "3000.000" || second.LineTotal.PostgreSQLString() != "3000" {
		t.Fatalf("CreateOrderItemRecord incomplets: %+v", store.itemRecords)
	}
	wantCalls := []string{"resolve-company", "find", "resolve-company", "schedule", "products", "stocks", "delivery", "number", "order", "items", "event", "detail"}
	if !reflect.DeepEqual(store.calls, wantCalls) {
		t.Fatalf("ordre de persistance=%v attendu=%v", store.calls, wantCalls)
	}
}

func TestCheckoutServiceExhaustsThreeCompleteOrderNumberAttempts(t *testing.T) {
	stores := []*checkoutServiceStoreDouble{validCheckoutServiceStore(t), validCheckoutServiceStore(t), validCheckoutServiceStore(t)}
	for _, store := range stores {
		store.insertOrderErr = ErrOrderNumberConflict
	}
	runner := &checkoutServiceRunnerDouble{stores: stores}
	numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-1", "FS-2", "FS-3"}}
	_, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), companyIdentity(), serviceRequest(nil))
	if !errors.Is(err, ErrOrderNumberRetriesExhausted) || runner.calls != 3 || numbers.calls != 3 {
		t.Fatalf("err=%v tx=%d numbers=%d", err, runner.calls, numbers.calls)
	}
	for index, store := range stores {
		if containsAnyString(store.calls, "items", "event", "detail") || countString(store.calls, "products") != 1 || countString(store.calls, "order") != 1 {
			t.Fatalf("tentative %d incorrecte: %v", index+1, store.calls)
		}
	}
}

func TestCheckoutServiceNumberRetryCanBecomeHistoricalMatch(t *testing.T) {
	first, second := validCheckoutServiceStore(t), validCheckoutServiceStore(t)
	first.insertOrderErr = ErrOrderNumberConflict
	second.retry.find = IdempotencyMatch{Order: Order{ID: 92}}
	second.retry.detail = OrderDetail{Order: Order{ID: 92}}
	second.retry.company.Company.Active = false
	second.retry.company.MainAccount.Active = false
	runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{first, second}}
	numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-1"}}
	detail, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), companyIdentity(), serviceRequest(nil))
	if err != nil || detail.Order.ID != 92 || runner.calls != 2 || numbers.calls != 1 || containsAnyString(second.calls, "schedule", "products", "stocks", "delivery", "order", "items", "event") {
		t.Fatalf("detail=%+v err=%v tx=%d numbers=%d calls2=%v", detail, err, runner.calls, numbers.calls, second.calls)
	}
}

type checkoutContextKey struct{}

type contextAwareCheckoutRunner struct {
	want   context.Context
	store  *checkoutServiceStoreDouble
	calls  int
	before error
}

func (runner *contextAwareCheckoutRunner) WithinTransaction(ctx context.Context, fn func(checkoutRetryStore, checkoutCreationStore) error) error {
	runner.calls++
	if ctx != runner.want {
		return errors.New("checkout context replaced")
	}
	if runner.before != nil {
		return runner.before
	}
	return fn(runner.store, runner.store)
}

func TestCheckoutServicePropagatesCancellationWithoutRetry(t *testing.T) {
	for _, test := range []struct {
		name   string
		before bool
		change func(*checkoutServiceStoreDouble)
	}{
		{"before_transaction", true, nil},
		{"during_pricing", false, func(store *checkoutServiceStoreDouble) { store.productErr = context.Canceled }},
		{"before_persistence", false, func(store *checkoutServiceStoreDouble) { store.deliveryErr = context.Canceled }},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), checkoutContextKey{}, test.name)
			store := validCheckoutServiceStore(t)
			if test.change != nil {
				test.change(store)
			}
			runner := &contextAwareCheckoutRunner{want: ctx, store: store}
			if test.before {
				runner.before = context.Canceled
			}
			numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-1"}}
			_, err := newCheckoutService(runner, numbers, time.Now).Checkout(ctx, companyIdentity(), serviceRequest(nil))
			if !errors.Is(err, context.Canceled) || runner.calls != 1 || numbers.calls != 0 {
				t.Fatalf("err=%v tx=%d numbers=%d calls=%v", err, runner.calls, numbers.calls, store.calls)
			}
		})
	}
}

func TestCheckoutServiceDoesNotMutateOrAliasCallerInput(t *testing.T) {
	companyID := int64(21)
	request := CheckoutRequest{IdempotencyKey: "immutable", CompanyID: &companyID, Items: []CheckoutItemRequest{
		{ProductID: 7, Quantity: "1.000"}, {ProductID: 2, Quantity: "1.000"},
	}}
	wantItems := append([]CheckoutItemRequest(nil), request.Items...)
	store := validCheckoutServiceStore(t)
	store.products = []LockedProduct{pricingProduct(t, 2, "PIECE", true, 1000), pricingProduct(t, 7, "KG", true, 4000)}
	store.stocks = []LockedStock{{ProductID: 2, Available: 1000}, {ProductID: 7, Available: 1000}}
	runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
	_, err := newCheckoutService(runner, &checkoutServiceNumberDouble{numbers: []string{"FS-1"}}, time.Now).Checkout(
		context.Background(), CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, request,
	)
	if err != nil {
		t.Fatal(err)
	}
	if companyID != 21 || request.CompanyID != &companyID || !reflect.DeepEqual(request.Items, wantItems) {
		t.Fatalf("entrée mutée: company=%d request=%+v", companyID, request)
	}
	if len(store.itemRecords) != 2 || store.itemRecords[0].ProductID != 2 || store.itemRecords[1].ProductID != 7 {
		t.Fatalf("copie canonique incorrecte: %+v", store.itemRecords)
	}
	request.Items[0].ProductID = 999
	companyID = 999
	if store.itemRecords[0].ProductID != 2 || store.orderRecord.Customer.CompanyID == nil || *store.orderRecord.Customer.CompanyID != 21 {
		t.Fatalf("résultat interne aliasé avec l'entrée: record=%+v items=%+v", store.orderRecord, store.itemRecords)
	}
}
