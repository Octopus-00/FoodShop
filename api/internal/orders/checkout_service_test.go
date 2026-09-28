package orders

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/schedule"
)

type checkoutServiceStoreDouble struct {
	retry           *retryStoreDouble
	products        []LockedProduct
	stocks          []LockedStock
	productErr      error
	stockErr        error
	delivery        DeliveryConfiguration
	deliveryErr     error
	shopDay         companyShopDay
	shopDayErr      error
	shopDayTimes    []time.Time
	insertOrderErr  error
	insertItemsErr  error
	insertEventErr  error
	order           Order
	calls           []string
	orderRecord     CreateOrderRecord
	itemRecords     []CreateOrderItemRecord
	eventActor      int64
	deliveryTimes   []time.Time
	orderIDForItems int64
	orderIDForEvent int64
}

func (store *checkoutServiceStoreDouble) ResolveIndividual(ctx context.Context, id int64) (IndividualResolution, error) {
	store.calls = append(store.calls, "resolve-individual")
	return store.retry.ResolveIndividual(ctx, id)
}
func (store *checkoutServiceStoreDouble) ResolveMainAccountCompany(ctx context.Context, id int64) (MainAccountCompanyResolution, error) {
	store.calls = append(store.calls, "resolve-company")
	return store.retry.ResolveMainAccountCompany(ctx, id)
}
func (store *checkoutServiceStoreDouble) ResolveEmployeeCompany(ctx context.Context, userID, companyID int64) (EmployeeCompanyResolution, error) {
	store.calls = append(store.calls, "resolve-employee")
	return store.retry.ResolveEmployeeCompany(ctx, userID, companyID)
}
func (store *checkoutServiceStoreDouble) FindByIdempotencyKey(ctx context.Context, owner int64, key string, hash [32]byte) (IdempotencyResult, error) {
	store.calls = append(store.calls, "find")
	return store.retry.FindByIdempotencyKey(ctx, owner, key, hash)
}
func (store *checkoutServiceStoreDouble) GetOrderDetail(ctx context.Context, id int64) (OrderDetail, error) {
	store.calls = append(store.calls, "detail")
	return store.retry.GetOrderDetail(ctx, id)
}
func (store *checkoutServiceStoreDouble) LockProducts(context.Context, catalogaudience.Audience, []int64) ([]LockedProduct, error) {
	store.calls = append(store.calls, "products")
	return store.products, store.productErr
}
func (store *checkoutServiceStoreDouble) LockStocks(context.Context, []int64) ([]LockedStock, error) {
	store.calls = append(store.calls, "stocks")
	return store.stocks, store.stockErr
}
func (store *checkoutServiceStoreDouble) LoadDeliveryConfiguration(_ context.Context, instant time.Time) (DeliveryConfiguration, error) {
	store.calls = append(store.calls, "delivery")
	store.deliveryTimes = append(store.deliveryTimes, instant)
	return store.delivery, store.deliveryErr
}
func (store *checkoutServiceStoreDouble) LoadCompanyShopDay(_ context.Context, instant time.Time) (companyShopDay, error) {
	store.calls = append(store.calls, "schedule")
	store.shopDayTimes = append(store.shopDayTimes, instant)
	return store.shopDay, store.shopDayErr
}
func (store *checkoutServiceStoreDouble) InsertOrder(_ context.Context, record CreateOrderRecord) (Order, error) {
	store.calls = append(store.calls, "order")
	store.orderRecord = record
	return store.order, store.insertOrderErr
}
func (store *checkoutServiceStoreDouble) InsertOrderItems(_ context.Context, orderID int64, records []CreateOrderItemRecord) ([]OrderItem, error) {
	store.calls = append(store.calls, "items")
	store.orderIDForItems = orderID
	store.itemRecords = records
	return nil, store.insertItemsErr
}
func (store *checkoutServiceStoreDouble) InsertCreatedEvent(_ context.Context, orderID int64, actor int64) (OrderEvent, error) {
	store.calls = append(store.calls, "event")
	store.orderIDForEvent = orderID
	store.eventActor = actor
	return OrderEvent{}, store.insertEventErr
}

type checkoutServiceRunnerDouble struct {
	stores []*checkoutServiceStoreDouble
	calls  int
	errors []error
}

func (runner *checkoutServiceRunnerDouble) WithinTransaction(_ context.Context, fn func(checkoutRetryStore, checkoutCreationStore) error) error {
	store := runner.stores[runner.calls]
	runner.calls++
	err := fn(store, store)
	runner.errors = append(runner.errors, err)
	return err
}

type checkoutServiceNumberDouble struct {
	numbers  []string
	err      error
	calls    int
	instants []time.Time
	hook     func()
}

func (generator *checkoutServiceNumberDouble) Generate(instant time.Time) (string, error) {
	generator.calls++
	generator.instants = append(generator.instants, instant)
	if generator.hook != nil {
		generator.hook()
	}
	if generator.err != nil {
		return "", generator.err
	}
	return generator.numbers[generator.calls-1], nil
}

// Les doubles enregistrent l'ordre du pipeline : validation, résolution, planning et transaction
// doivent s'arrêter exactement à la première frontière en erreur.
func TestCheckoutServiceValidatesBeforeClockAndTransaction(t *testing.T) {
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		request  CheckoutRequest
		want     error
	}{
		{"identity", CheckoutIdentity{}, validServiceRequest(), ErrInvalidCheckoutIdentity},
		{"request", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, CheckoutRequest{}, ErrInvalidIdempotencyKey},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &checkoutServiceRunnerDouble{}
			clockCalls := 0
			service := newCheckoutService(runner, &checkoutServiceNumberDouble{}, func() time.Time { clockCalls++; return time.Now() })
			_, err := service.Checkout(context.Background(), test.identity, test.request)
			if !errors.Is(err, test.want) || runner.calls != 0 || clockCalls != 0 {
				t.Fatalf("validation tardive: err=%v tx=%d clock=%d", err, runner.calls, clockCalls)
			}
		})
	}
}

func TestCheckoutServiceCreatesIndividualCompanyAndEmployee(t *testing.T) {
	logicalNow := time.Date(2026, 9, 7, 9, 0, 0, 0, mustDeliveryLocation(t, "Europe/Zurich"))
	companyID := int64(21)
	for _, test := range []struct {
		name              string
		identity          CheckoutIdentity
		companyID         *int64
		wantOwner         int64
		wantActor         int64
		wantPayment       PaymentMode
		wantDate          string
		wantScheduleCalls int
		wantDeliveryCalls int
	}{
		{"individual", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, 11, 11, PaymentModeDelivery, "2026-09-08", 0, 0},
		{"company", companyIdentity(), nil, 12, 12, PaymentModeInvoice, "2026-09-08", 1, 1},
		{"employee", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, 12, 30, PaymentModeInvoice, "2026-09-08", 0, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validCheckoutServiceStore(t)
			runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
			numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-20260907-ABC123"}, hook: func() { store.calls = append(store.calls, "number") }}
			clockCalls := 0
			service := newCheckoutService(runner, numbers, func() time.Time { clockCalls++; return logicalNow })
			detail, err := service.Checkout(context.Background(), test.identity, serviceRequest(test.companyID))
			if err != nil || detail.Order.ID != 77 || runner.calls != 1 || clockCalls != 1 || numbers.calls != 1 {
				t.Fatalf("Checkout=%+v err=%v tx=%d clock=%d numbers=%d", detail, err, runner.calls, clockCalls, numbers.calls)
			}
			record := store.orderRecord
			if record.Customer.CustomerUserID != test.wantOwner || record.Customer.CreatedByUserID != test.wantActor ||
				record.Customer.PaymentMode != test.wantPayment || record.Status != OrderStatusPending || record.PaymentStatus != PaymentStatusPending ||
				record.PlannedDeliveryDate.Format("2006-01-02") != test.wantDate || record.IdempotencyKey != "service-key" ||
				record.TotalHT.PostgreSQLString() != "5000" || len(store.itemRecords) != 1 || store.eventActor != test.wantActor {
				t.Fatalf("record final incorrect: %+v items=%+v actor=%d", record, store.itemRecords, store.eventActor)
			}
			if countString(store.calls, "schedule") != test.wantScheduleCalls || countString(store.calls, "delivery") != test.wantDeliveryCalls || indexString(store.calls, "number") < indexString(store.calls, "stocks") ||
				(test.wantDeliveryCalls == 1 && indexString(store.calls, "number") < indexString(store.calls, "delivery")) {
				t.Fatalf("ordre Delivery/Number incorrect: %v", store.calls)
			}
		})
	}
}

func TestCheckoutServiceMatchSkipsCreationPipeline(t *testing.T) {
	store := validCheckoutServiceStore(t)
	store.retry.find = IdempotencyMatch{Order: Order{ID: 44}}
	store.retry.detail = OrderDetail{Order: Order{ID: 44}}
	store.retry.company.Company.Active = false
	store.retry.company.MainAccount.Active = false
	runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
	numbers := &checkoutServiceNumberDouble{}
	detail, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), companyIdentity(), serviceRequest(nil))
	if err != nil || detail.Order.ID != 44 || numbers.calls != 0 ||
		containsAnyString(store.calls, "schedule", "products", "stocks", "delivery", "order", "items", "event") {
		t.Fatalf("Match a lancé la création: detail=%+v err=%v calls=%v numbers=%d", detail, err, store.calls, numbers.calls)
	}
}

func TestCheckoutServiceHistoricalMismatchSkipsCreationPipeline(t *testing.T) {
	store := validCheckoutServiceStore(t)
	store.retry.find = IdempotencyMismatch{ExistingOrderID: 44}
	store.retry.company.Company.Active = false
	store.retry.company.MainAccount.Active = false
	runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
	numbers := &checkoutServiceNumberDouble{}
	_, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), companyIdentity(), serviceRequest(nil))
	if !errors.Is(err, ErrIdempotencyConflict) || numbers.calls != 0 ||
		containsAnyString(store.calls, "schedule", "products", "stocks", "delivery", "order", "items", "event", "detail") {
		t.Fatalf("Mismatch a lancé la création: err=%v calls=%v numbers=%d", err, store.calls, numbers.calls)
	}
}

func TestCheckoutServiceAppliesShopScheduleOnlyToNewMainAccountCompanyOrders(t *testing.T) {
	companyID := int64(21)
	logicalNow := time.Date(2026, 9, 7, 16, 0, 0, 0, mustDeliveryLocation(t, "Europe/Zurich"))
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		company  *int64
		want     error
		calls    int
	}{
		{"company_closed", companyIdentity(), nil, ErrCompanyShopClosed, 1},
		{"employee_ignores_closed_shop", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, nil, 0},
		{"individual_ignores_closed_shop", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validCheckoutServiceStore(t)
			store.shopDay.Ranges = []schedule.Range{{Start: "08:00", End: "16:00"}}
			runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
			_, err := newCheckoutService(runner, &checkoutServiceNumberDouble{numbers: []string{"FS-1"}}, func() time.Time {
				return logicalNow
			}).Checkout(context.Background(), test.identity, serviceRequest(test.company))
			if !errors.Is(err, test.want) || countString(store.calls, "schedule") != test.calls {
				t.Fatalf("err=%v attendue=%v calls=%v", err, test.want, store.calls)
			}
			if test.want != nil && containsAnyString(store.calls, "products", "stocks", "delivery", "number", "order", "items", "event") {
				t.Fatalf("pipeline poursuivi après fermeture: %v", store.calls)
			}
		})
	}
}

func TestCheckoutServiceAuthorizationErrorsPrecedeClosedShop(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		company  *int64
		change   func(*checkoutServiceStoreDouble)
		want     error
	}{
		{"company_inactive", companyIdentity(), nil, func(store *checkoutServiceStoreDouble) {
			store.retry.company.Company.Active = false
		}, ErrCompanyInactive},
		{"main_account_inactive", companyIdentity(), nil, func(store *checkoutServiceStoreDouble) {
			store.retry.company.MainAccount.Active = false
		}, ErrCustomerInactive},
		{"employee_inactive", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, func(store *checkoutServiceStoreDouble) {
			store.retry.employee.Employee.Active = false
		}, ErrCustomerInactive},
		{"permission_inactive", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, func(store *checkoutServiceStoreDouble) {
			store.retry.employee.Permission.Active = false
		}, ErrEmployeePermissionInactive},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validCheckoutServiceStore(t)
			store.shopDay.Ranges = nil
			test.change(store)
			_, err := newCheckoutService(
				&checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}},
				&checkoutServiceNumberDouble{}, time.Now,
			).Checkout(context.Background(), test.identity, serviceRequest(test.company))
			if !errors.Is(err, test.want) || containsAnyString(store.calls, "schedule", "products", "order") {
				t.Fatalf("priorité err=%v attendue=%v calls=%v", err, test.want, store.calls)
			}
		})
	}
}

func TestCheckoutServiceStopsAtPipelineErrors(t *testing.T) {
	private := errors.New("private failure")
	for _, test := range []struct {
		name   string
		change func(*checkoutServiceStoreDouble, *checkoutServiceNumberDouble)
		want   error
		forbid []string
	}{
		{"product", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.products[0].Active = false
		}, ErrProductInactive, []string{"stocks", "delivery", "number", "order"}},
		{"schedule_closed", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.shopDay.Ranges = nil
		}, ErrCompanyShopClosed, []string{"products", "stocks", "delivery", "number", "order"}},
		{"schedule_invalid", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.shopDay.Timezone = "Invalid/Timezone"
		}, ErrInvalidDeliveryConfiguration, []string{"products", "stocks", "delivery", "number", "order"}},
		{"stock_missing", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.stockErr = StockNotFoundError{ProductID: 7}
		}, ErrStockNotFound, []string{"delivery", "number", "order"}},
		{"stock_insufficient", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) { store.stocks[0].Available = 1 }, ErrInsufficientStock, []string{"delivery", "number", "order"}},
		{"minimum", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.products[0].NormalPrice = 100
		}, ErrMinimumOrderAmount, []string{"delivery", "number", "order"}},
		{"delivery", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.deliveryErr = ErrDeliveryConfigurationMissing
		}, ErrDeliveryConfigurationMissing, []string{"number", "order"}},
		{"number", func(_ *checkoutServiceStoreDouble, numbers *checkoutServiceNumberDouble) { numbers.err = private }, private, []string{"order"}},
		{"insert_order", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.insertOrderErr = private
		}, private, []string{"items", "event", "detail"}},
		{"insert_items", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.insertItemsErr = private
		}, private, []string{"event", "detail"}},
		{"insert_event", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.insertEventErr = private
		}, private, []string{"detail"}},
		{"final_detail", func(store *checkoutServiceStoreDouble, _ *checkoutServiceNumberDouble) {
			store.retry.detailErr = private
		}, private, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validCheckoutServiceStore(t)
			runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{store}}
			numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-1"}, hook: func() { store.calls = append(store.calls, "number") }}
			test.change(store, numbers)
			identity, request := companyIdentity(), serviceRequest(nil)
			if test.name == "minimum" {
				identity = CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}
			}
			_, err := newCheckoutService(runner, numbers, time.Now).Checkout(context.Background(), identity, request)
			if !errors.Is(err, test.want) || containsAnyString(store.calls, test.forbid...) || runner.calls != 1 {
				t.Fatalf("arrêt pipeline incorrect: err=%v calls=%v tx=%d", err, store.calls, runner.calls)
			}
		})
	}
}

func TestCheckoutServiceRetriesCompletePipelineWithSameLogicalNow(t *testing.T) {
	first, second := validCheckoutServiceStore(t), validCheckoutServiceStore(t)
	first.insertOrderErr = ErrOrderNumberConflict
	runner := &checkoutServiceRunnerDouble{stores: []*checkoutServiceStoreDouble{first, second}}
	numbers := &checkoutServiceNumberDouble{numbers: []string{"FS-1", "FS-2"}}
	instant := time.Date(2026, 9, 7, 9, 0, 0, 0, mustDeliveryLocation(t, "Europe/Zurich"))
	endsAt := instant.Add(time.Hour)
	first.products[0].Promotion = pricingPromotion(4000, true, &instant, &endsAt)
	second.products[0].Promotion = pricingPromotion(4000, true, &instant, &endsAt)
	clockCalls := 0
	detail, err := newCheckoutService(runner, numbers, func() time.Time {
		clockCalls++
		return instant.Add(time.Duration(clockCalls-1) * time.Hour)
	}).Checkout(context.Background(), companyIdentity(), serviceRequest(nil))
	if err != nil || detail.Order.ID != 77 || runner.calls != 2 || numbers.calls != 2 || clockCalls != 1 ||
		countString(first.calls, "products") != 1 || countString(second.calls, "products") != 1 ||
		countString(first.calls, "delivery") != 1 || countString(second.calls, "delivery") != 1 ||
		!reflect.DeepEqual(first.deliveryTimes, []time.Time{instant}) ||
		!reflect.DeepEqual(second.deliveryTimes, []time.Time{instant}) ||
		!reflect.DeepEqual(first.shopDayTimes, []time.Time{instant}) ||
		!reflect.DeepEqual(second.shopDayTimes, []time.Time{instant}) ||
		first.orderRecord.TotalHT.PostgreSQLString() != "4000" || second.itemRecords[0].UnitPrice != 4000 ||
		!reflect.DeepEqual(numbers.instants, []time.Time{instant, instant}) {
		t.Fatalf("retry Service incorrect: detail=%+v err=%v tx=%d calls1=%v calls2=%v instants=%v", detail, err, runner.calls, first.calls, second.calls, numbers.instants)
	}
}

func validCheckoutServiceStore(t *testing.T) *checkoutServiceStoreDouble {
	t.Helper()
	product := pricingProduct(t, 7, "KG", true, 5000)
	configuration := deliveryTestConfiguration(t)
	retry := validRetryStore()
	retry.find = IdempotencyAbsent{}
	retry.detail = OrderDetail{Order: Order{ID: 77}}
	return &checkoutServiceStoreDouble{
		retry: retry, products: []LockedProduct{product}, stocks: []LockedStock{{ProductID: 7, Available: 1000}},
		shopDay:  companyShopDay{Timezone: "Europe/Zurich", Ranges: []schedule.Range{{Start: "00:00", End: "24:00"}}},
		delivery: configuration, order: Order{ID: 77},
	}
}

func validServiceRequest() CheckoutRequest { return serviceRequest(nil) }
func serviceRequest(companyID *int64) CheckoutRequest {
	return CheckoutRequest{IdempotencyKey: "service-key", CompanyID: companyID,
		Items: []CheckoutItemRequest{{ProductID: 7, Quantity: "1.000"}}}
}
func countString(values []string, target string) int {
	count := 0
	for _, value := range values {
		if value == target {
			count++
		}
	}
	return count
}
func indexString(values []string, target string) int {
	for index, value := range values {
		if value == target {
			return index
		}
	}
	return -1
}
func containsAnyString(values []string, targets ...string) bool {
	for _, target := range targets {
		if indexString(values, target) >= 0 {
			return true
		}
	}
	return false
}
