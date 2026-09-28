package orders

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

type retryStoreDouble struct {
	individual  IndividualResolution
	company     MainAccountCompanyResolution
	employee    EmployeeCompanyResolution
	employees   []EmployeeCompanyResolution
	resolveErr  error
	find        IdempotencyResult
	findErr     error
	detail      OrderDetail
	detailErr   error
	resolve     []string
	findCalls   int
	detailCalls int
	owners      []int64
	hashes      [][32]byte
}

func (store *retryStoreDouble) ResolveIndividual(context.Context, int64) (IndividualResolution, error) {
	store.resolve = append(store.resolve, "individual")
	return store.individual, store.resolveErr
}

func (store *retryStoreDouble) ResolveMainAccountCompany(context.Context, int64) (MainAccountCompanyResolution, error) {
	store.resolve = append(store.resolve, "company")
	return store.company, store.resolveErr
}

func (store *retryStoreDouble) ResolveEmployeeCompany(context.Context, int64, int64) (EmployeeCompanyResolution, error) {
	store.resolve = append(store.resolve, "employee")
	if len(store.employees) > 0 {
		resolution := store.employees[0]
		store.employees = store.employees[1:]
		return resolution, store.resolveErr
	}
	return store.employee, store.resolveErr
}

func (store *retryStoreDouble) FindByIdempotencyKey(_ context.Context, owner int64, _ string, hash [32]byte) (IdempotencyResult, error) {
	store.findCalls++
	store.owners = append(store.owners, owner)
	store.hashes = append(store.hashes, hash)
	return store.find, store.findErr
}

func (store *retryStoreDouble) GetOrderDetail(context.Context, int64) (OrderDetail, error) {
	store.detailCalls++
	return store.detail, store.detailErr
}

type retryTransactionRunnerDouble struct {
	stores []*retryStoreDouble
	calls  int
	events []string
}

func (runner *retryTransactionRunnerDouble) WithinTransaction(_ context.Context, fn func(checkoutRetryStore, checkoutCreationStore) error) error {
	runner.calls++
	index := runner.calls - 1
	if index >= len(runner.stores) {
		return errors.New("unexpected transaction")
	}
	runner.events = append(runner.events, fmt.Sprintf("begin-%d", runner.calls))
	err := fn(runner.stores[index], nil)
	runner.events = append(runner.events, fmt.Sprintf("end-%d", runner.calls))
	return err
}

type retryNumberGeneratorDouble struct {
	numbers  []string
	err      error
	calls    int
	instants []time.Time
}

func (generator *retryNumberGeneratorDouble) Generate(instant time.Time) (string, error) {
	generator.calls++
	generator.instants = append(generator.instants, instant)
	if generator.err != nil {
		return "", generator.err
	}
	return generator.numbers[generator.calls-1], nil
}

// Les doubles de transaction distinguent replay, collision de numéro et course d'idempotence. Une
// transaction perdante doit rollback avant toute récupération dans une nouvelle transaction.
func TestResolveIdempotencyOwnerIgnoresActivityButPreservesStructure(t *testing.T) {
	companyID := int64(21)
	tests := []struct {
		name     string
		identity CheckoutIdentity
		request  ParsedCheckoutRequest
		store    *retryStoreDouble
		want     idempotencyOwner
		wantErr  error
	}{
		{
			name:     "individual",
			identity: CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"},
			request:  retryRequest(t, nil), store: validRetryStore(), want: idempotencyOwner{CustomerUserID: 11},
		},
		{
			name:     "inactive_company_and_main",
			identity: CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"},
			request:  retryRequest(t, nil), store: inactiveCompanyRetryStore(),
			want: idempotencyOwner{CustomerUserID: 12, CompanyID: &companyID},
		},
		{
			name:     "inactive_employee_company_permission_and_main",
			identity: CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"},
			request:  retryRequest(t, &companyID), store: inactiveEmployeeRetryStore(),
			want: idempotencyOwner{CustomerUserID: 12, CompanyID: &companyID},
		},
		{
			name:     "missing_employee_permission",
			identity: CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"},
			request:  retryRequest(t, &companyID),
			store:    &retryStoreDouble{resolveErr: ErrEmployeePermissionNotFound}, wantErr: ErrEmployeePermissionNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveIdempotencyOwner(context.Background(), test.store, test.identity, test.request)
			if !errors.Is(err, test.wantErr) || (test.wantErr == nil && !sameIdempotencyOwner(got, test.want)) {
				t.Fatalf("owner=%+v err=%v attendu=%+v/%v", got, err, test.want, test.wantErr)
			}
			if test.name == "individual" && len(test.store.resolve) != 0 {
				t.Fatal("Individual structurel a consulté un autre propriétaire")
			}
		})
	}
}

func TestCheckoutCoordinatorMatchAndMismatchSkipBusinessResolution(t *testing.T) {
	for _, test := range []struct {
		name     string
		result   IdempotencyResult
		inactive bool
		want     error
	}{
		{"match_active", IdempotencyMatch{Order: Order{ID: 80}}, false, nil},
		{"match_inactive", IdempotencyMatch{Order: Order{ID: 80}}, true, nil},
		{"mismatch_active", IdempotencyMismatch{ExistingOrderID: 80}, false, ErrIdempotencyConflict},
		{"mismatch_inactive", IdempotencyMismatch{ExistingOrderID: 80}, true, ErrIdempotencyConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := validRetryStore()
			if test.inactive {
				store = inactiveCompanyRetryStore()
			}
			store.find = test.result
			store.detail = OrderDetail{Order: Order{ID: 80}}
			runner := &retryTransactionRunnerDouble{stores: []*retryStoreDouble{store}}
			numbers := &retryNumberGeneratorDouble{}
			createCalls := 0
			coordinator := retryCoordinator(runner, numbers, time.Now)
			got, err := coordinator.coordinate(context.Background(), companyIdentity(), retryRequest(t, nil), func(context.Context, checkoutCreationStore, ResolvedCustomer, [32]byte, time.Time, func() (string, error)) (OrderDetail, error) {
				createCalls++
				return OrderDetail{}, nil
			})
			if !errors.Is(err, test.want) || (test.want == nil && got.Order.ID != 80) {
				t.Fatalf("detail=%+v err=%v", got, err)
			}
			if len(store.resolve) != 1 || store.resolve[0] != "company" || numbers.calls != 0 || createCalls != 0 || runner.calls != 1 {
				t.Fatalf("résolution métier/génération/callback inattendu: resolve=%v numbers=%d create=%d tx=%d", store.resolve, numbers.calls, createCalls, runner.calls)
			}
		})
	}
}

func TestCheckoutIdempotencyHashUsesResolvedCommercialCompany(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name     string
		identity CheckoutIdentity
		company  *int64
		store    *retryStoreDouble
	}{
		{"individual", CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, validRetryStore()},
		{"main_account", companyIdentity(), nil, validRetryStore()},
		{"employee", CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, validRetryStore()},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.store.find = IdempotencyAbsent{}
			request := retryRequest(t, test.company)
			owner, hash, _, err := lookupCheckoutIdempotency(context.Background(), test.store, test.identity, request)
			if err != nil {
				t.Fatal(err)
			}
			var expectedCompany *int64
			if test.name != "individual" {
				expectedCompany = &companyID
			}
			expected, err := CanonicalCheckoutHash(expectedCompany, checkoutItemIdentities(request.Items))
			if err != nil || hash != expected || test.store.hashes[0] != expected ||
				(test.name == "individual" && owner.CompanyID != nil) || (test.name != "individual" && *owner.CompanyID != companyID) {
				t.Fatalf("hash/Company incorrect: owner=%+v hash=%x attendu=%x err=%v", owner, hash, expected, err)
			}
		})
	}
}

func TestCheckoutCoordinatorAbsentRequiresBusinessResolution(t *testing.T) {
	companyID := int64(21)
	for _, test := range []struct {
		name     string
		store    *retryStoreDouble
		identity CheckoutIdentity
		company  *int64
		wantErr  error
	}{
		{"active", validRetryStore(), companyIdentity(), nil, nil},
		{"inactive_individual", retryStoreWith(t, func(store *retryStoreDouble) { store.individual.User.Active = false }), CheckoutIdentity{UserID: 11, Role: "USER", CustomerType: "INDIVIDUAL"}, nil, ErrCustomerInactive},
		{"inactive_company", retryStoreWith(t, func(store *retryStoreDouble) { store.company.Company.Active = false }), companyIdentity(), nil, ErrCompanyInactive},
		{"inactive_main", retryStoreWith(t, func(store *retryStoreDouble) { store.company.MainAccount.Active = false }), companyIdentity(), nil, ErrCustomerInactive},
		{"inactive_employee", retryStoreWith(t, func(store *retryStoreDouble) { store.employee.Employee.Active = false }), CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, ErrCustomerInactive},
		{"inactive_employee_company", retryStoreWith(t, func(store *retryStoreDouble) { store.employee.Company.Active = false }), CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, ErrCompanyInactive},
		{"inactive_permission", retryStoreWith(t, func(store *retryStoreDouble) { store.employee.Permission.Active = false }), CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, ErrEmployeePermissionInactive},
		{"inactive_employee_main", retryStoreWith(t, func(store *retryStoreDouble) { store.employee.MainAccount.Active = false }), CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, &companyID, ErrCustomerInactive},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := test.store
			store.find = IdempotencyAbsent{}
			runner := &retryTransactionRunnerDouble{stores: []*retryStoreDouble{store}}
			numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1"}}
			createCalls := 0
			_, err := retryCoordinator(runner, numbers, time.Now).coordinate(context.Background(), test.identity, retryRequest(t, test.company),
				func(_ context.Context, _ checkoutCreationStore, _ ResolvedCustomer, _ [32]byte, _ time.Time, generate func() (string, error)) (OrderDetail, error) {
					createCalls++
					if _, err := generate(); err != nil {
						return OrderDetail{}, err
					}
					return OrderDetail{Order: Order{ID: 90}}, nil
				})
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("erreur=%v attendue=%v", err, test.wantErr)
			}
			if test.wantErr == nil && (createCalls != 1 || numbers.calls != 1) {
				t.Fatalf("création active incorrecte: create=%d numbers=%d", createCalls, numbers.calls)
			}
			if test.wantErr != nil && (createCalls != 0 || numbers.calls != 0) {
				t.Fatal("nouvelle création tentée malgré état inactif")
			}
		})
	}
}

func TestCheckoutCoordinatorRetriesOrderNumberWithOneLogicalInstant(t *testing.T) {
	instant := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	clockCalls := 0
	clock := func() time.Time { clockCalls++; return instant.Add(time.Duration(clockCalls-1) * time.Hour) }
	stores := []*retryStoreDouble{validRetryStore(), validRetryStore()}
	for _, store := range stores {
		store.find = IdempotencyAbsent{}
	}
	runner := &retryTransactionRunnerDouble{stores: stores}
	numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1", "FS-2"}}
	callbackCalls := 0
	detail, err := retryCoordinator(runner, numbers, clock).coordinate(context.Background(), companyIdentity(), retryRequest(t, nil),
		func(_ context.Context, _ checkoutCreationStore, _ ResolvedCustomer, _ [32]byte, got time.Time, generate func() (string, error)) (OrderDetail, error) {
			callbackCalls++
			number, err := generate()
			if err != nil {
				return OrderDetail{}, err
			}
			if got != instant || number != numbers.numbers[callbackCalls-1] {
				t.Fatal("instant ou numéro non conservé")
			}
			if callbackCalls == 1 {
				return OrderDetail{}, ErrOrderNumberConflict
			}
			return OrderDetail{Order: Order{ID: 91}}, nil
		})
	if err != nil || detail.Order.ID != 91 || runner.calls != 2 || callbackCalls != 2 || numbers.calls != 2 || clockCalls != 1 {
		t.Fatalf("retry incorrect: detail=%+v err=%v tx=%d callback=%d numbers=%d clock=%d", detail, err, runner.calls, callbackCalls, numbers.calls, clockCalls)
	}
	if !reflect.DeepEqual(numbers.instants, []time.Time{instant, instant}) {
		t.Fatalf("instants générateur=%v", numbers.instants)
	}
}

func TestCheckoutCoordinatorStopsAfterThreeNumberCollisions(t *testing.T) {
	stores := []*retryStoreDouble{validRetryStore(), validRetryStore(), validRetryStore()}
	for _, store := range stores {
		store.find = IdempotencyAbsent{}
	}
	runner := &retryTransactionRunnerDouble{stores: stores}
	numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1", "FS-2", "FS-3"}}
	callbacks := 0
	_, err := retryCoordinator(runner, numbers, time.Now).coordinate(context.Background(), companyIdentity(), retryRequest(t, nil),
		func(_ context.Context, _ checkoutCreationStore, _ ResolvedCustomer, _ [32]byte, _ time.Time, generate func() (string, error)) (OrderDetail, error) {
			callbacks++
			if _, err := generate(); err != nil {
				return OrderDetail{}, err
			}
			return OrderDetail{}, ErrOrderNumberConflict
		})
	if !errors.Is(err, ErrOrderNumberRetriesExhausted) || runner.calls != 3 || numbers.calls != 3 || callbacks != 3 {
		t.Fatalf("épuisement incorrect: err=%v tx=%d numbers=%d callbacks=%d", err, runner.calls, numbers.calls, callbacks)
	}
}

func TestCheckoutCoordinatorPrioritizesMatchOnNumberRetry(t *testing.T) {
	first, second := validRetryStore(), inactiveCompanyRetryStore()
	first.find = IdempotencyAbsent{}
	second.find, second.detail = IdempotencyMatch{Order: Order{ID: 92}}, OrderDetail{Order: Order{ID: 92}}
	runner := &retryTransactionRunnerDouble{stores: []*retryStoreDouble{first, second}}
	numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1"}}
	callbacks := 0
	detail, err := retryCoordinator(runner, numbers, time.Now).coordinate(context.Background(), companyIdentity(), retryRequest(t, nil),
		func(_ context.Context, _ checkoutCreationStore, _ ResolvedCustomer, _ [32]byte, _ time.Time, generate func() (string, error)) (OrderDetail, error) {
			callbacks++
			if _, err := generate(); err != nil {
				return OrderDetail{}, err
			}
			return OrderDetail{}, ErrOrderNumberConflict
		})
	if err != nil || detail.Order.ID != 92 || runner.calls != 2 || numbers.calls != 1 || callbacks != 1 || len(second.resolve) != 1 {
		t.Fatalf("priorité Match incorrecte: detail=%+v err=%v tx=%d numbers=%d callbacks=%d resolve2=%v", detail, err, runner.calls, numbers.calls, callbacks, second.resolve)
	}
}

func TestCheckoutCoordinatorReconcilesIdempotencyRaceInNewTransaction(t *testing.T) {
	for _, test := range []struct {
		name   string
		result IdempotencyResult
		want   error
	}{
		{"match_after_permission_inactive", IdempotencyMatch{Order: Order{ID: 93}}, nil},
		{"mismatch", IdempotencyMismatch{ExistingOrderID: 93}, ErrIdempotencyConflict},
		{"absent", IdempotencyAbsent{}, ErrIdempotencyReconciliationFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			companyID := int64(21)
			first := validRetryStore()
			first.find = IdempotencyAbsent{}
			second := inactiveEmployeeRetryStore()
			second.find, second.detail = test.result, OrderDetail{Order: Order{ID: 93}}
			runner := &retryTransactionRunnerDouble{stores: []*retryStoreDouble{first, second}}
			numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1"}}
			callbacks := 0
			detail, err := retryCoordinator(runner, numbers, time.Now).coordinate(context.Background(), CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, retryRequest(t, &companyID),
				func(_ context.Context, _ checkoutCreationStore, _ ResolvedCustomer, _ [32]byte, _ time.Time, generate func() (string, error)) (OrderDetail, error) {
					callbacks++
					if _, err := generate(); err != nil {
						return OrderDetail{}, err
					}
					return OrderDetail{}, ErrIdempotencyKeyConflict
				})
			if !errors.Is(err, test.want) || (test.want == nil && detail.Order.ID != 93) || runner.calls != 2 || callbacks != 1 || numbers.calls != 1 {
				t.Fatalf("réconciliation incorrecte: detail=%+v err=%v tx=%d callback=%d numbers=%d", detail, err, runner.calls, callbacks, numbers.calls)
			}
			if !reflect.DeepEqual(runner.events, []string{"begin-1", "end-1", "begin-2", "end-2"}) || len(second.resolve) != 1 {
				t.Fatalf("transactions/résolution métier incorrectes: events=%v resolve2=%v", runner.events, second.resolve)
			}
		})
	}
}

func TestCheckoutCoordinatorDoesNotRetryOrdinaryErrors(t *testing.T) {
	for _, returned := range []error{ErrInsufficientStock, errors.New("technical failure")} {
		store := validRetryStore()
		store.find = IdempotencyAbsent{}
		runner := &retryTransactionRunnerDouble{stores: []*retryStoreDouble{store}}
		numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1"}}
		_, err := retryCoordinator(runner, numbers, time.Now).coordinate(context.Background(), companyIdentity(), retryRequest(t, nil),
			func(_ context.Context, _ checkoutCreationStore, _ ResolvedCustomer, _ [32]byte, _ time.Time, generate func() (string, error)) (OrderDetail, error) {
				if _, err := generate(); err != nil {
					return OrderDetail{}, err
				}
				return OrderDetail{}, returned
			})
		if !errors.Is(err, returned) || runner.calls != 1 || numbers.calls != 1 {
			t.Fatalf("erreur ordinaire retryée: err=%v tx=%d", err, runner.calls)
		}
	}
}

func TestCheckoutCoordinatorRejectsOwnerChangeBeforeCreation(t *testing.T) {
	store := validRetryStore()
	store.find = IdempotencyAbsent{}
	first, second := validEmployeeResolution(), validEmployeeResolution()
	second.Company.MainAccountUserID = 13
	second.MainAccount.ID = 13
	second.MainAccount.Email = "other@example.invalid"
	store.employees = []EmployeeCompanyResolution{first, second}
	runner := &retryTransactionRunnerDouble{stores: []*retryStoreDouble{store}}
	numbers := &retryNumberGeneratorDouble{numbers: []string{"FS-1"}}
	companyID := int64(21)
	_, err := retryCoordinator(runner, numbers, time.Now).coordinate(context.Background(),
		CheckoutIdentity{UserID: 30, Role: "EMPLOYEE"}, retryRequest(t, &companyID),
		func(context.Context, checkoutCreationStore, ResolvedCustomer, [32]byte, time.Time, func() (string, error)) (OrderDetail, error) {
			return OrderDetail{}, nil
		})
	if !errors.Is(err, errInconsistentIdempotencyOwner) || numbers.calls != 0 {
		t.Fatalf("changement owner non détecté: err=%v numbers=%d", err, numbers.calls)
	}
}

func retryCoordinator(runner checkoutTransactionRunner, numbers checkoutOrderNumberGenerator, now func() time.Time) *checkoutAttemptCoordinator {
	return &checkoutAttemptCoordinator{transactions: runner, numbers: numbers, now: now}
}

func retryRequest(t *testing.T, companyID *int64) ParsedCheckoutRequest {
	t.Helper()
	return ParsedCheckoutRequest{IdempotencyKey: "retry-key", CompanyID: companyID,
		Items: []ParsedCheckoutItem{{ProductID: 7, Quantity: mustPricingQuantity(t, "1.000")}}}
}

func companyIdentity() CheckoutIdentity {
	return CheckoutIdentity{UserID: 12, Role: "USER", CustomerType: "COMPANY"}
}

func validRetryStore() *retryStoreDouble {
	return &retryStoreDouble{
		individual: IndividualResolution{User: validIndividualFacts()},
		company:    MainAccountCompanyResolution{Company: validCompanyFacts(), MainAccount: validMainAccountFacts()},
		employee:   validEmployeeResolution(),
	}
}

func inactiveCompanyRetryStore() *retryStoreDouble {
	store := validRetryStore()
	store.company.Company.Active = false
	store.company.MainAccount.Active = false
	return store
}

func inactiveEmployeeRetryStore() *retryStoreDouble {
	store := validRetryStore()
	store.employee.Employee.Active = false
	store.employee.Company.Active = false
	store.employee.Permission.Active = false
	store.employee.MainAccount.Active = false
	return store
}

func retryStoreWith(t *testing.T, change func(*retryStoreDouble)) *retryStoreDouble {
	t.Helper()
	store := validRetryStore()
	change(store)
	return store
}

func sameIdempotencyOwner(left, right idempotencyOwner) bool {
	if left.CustomerUserID != right.CustomerUserID {
		return false
	}
	if left.CompanyID == nil || right.CompanyID == nil {
		return left.CompanyID == nil && right.CompanyID == nil
	}
	return *left.CompanyID == *right.CompanyID
}
