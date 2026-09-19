package orders

import (
	"context"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestInsertOrderSerializesAndMapsAllFields(t *testing.T) {
	record := orderRecordForRepositoryTest(t)
	db := &customerDBDouble{rows: []pgx.Row{orderRowForRepositoryTest(record, 71)}}
	order, err := (&TransactionStore{db: db}).InsertOrder(context.Background(), record)
	if err != nil {
		t.Fatal(err)
	}
	if order.ID != 71 || order.OrderNumber != record.OrderNumber || order.CustomerUserID != record.Customer.CustomerUserID ||
		order.CompanyID != nil || order.CustomerNumber != nil || order.CustomerPhone != nil {
		t.Fatalf("Order mappée incorrectement: %+v", order)
	}
	if order.TotalHTExact.PostgreSQLString() != "24.875" || order.TotalHT.PostgreSQLString() != "25" ||
		order.TotalVAT.PostgreSQLString() != "2" || order.CashRounding.PostgreSQLString() != "-2" ||
		order.TotalTTC.PostgreSQLString() != "25" || order.TTCRoundingPolicy != TTCRoundingPolicyCash005 {
		t.Fatalf("Money mappée incorrectement: %+v", order)
	}
	if len(db.args) != 1 || len(db.args[0]) != 25 {
		t.Fatalf("arguments InsertOrder=%#v", db.args)
	}
	args := db.args[0]
	if args[0] != record.OrderNumber || args[1] != int64(10) || args[2] != (*int64)(nil) || args[3] != int64(10) ||
		args[18] != "24.875" || args[19] != "25" || args[20] != "2" || args[21] != int16(-2) ||
		args[22] != "25" || args[23] != record.TTCRoundingPolicy || args[24] != OrderCustomerTypeIndividual {
		t.Fatalf("sérialisation InsertOrder incorrecte: %#v", args)
	}
	if got, ok := args[17].([]byte); !ok || !reflect.DeepEqual(got, record.IdempotencyRequestHash[:]) {
		t.Fatalf("hash SQL incorrect: %#v", args[17])
	}
}

func TestInsertOrderRejectsInvalidCustomerTypeBeforeSQL(t *testing.T) {
	for _, customerType := range []OrderCustomerType{"", "UNKNOWN"} {
		t.Run(string(customerType), func(t *testing.T) {
			record := orderRecordForRepositoryTest(t)
			record.Customer.CustomerType = customerType
			db := &customerDBDouble{}
			_, err := (&TransactionStore{db: db}).InsertOrder(context.Background(), record)
			if err == nil || len(db.args) != 0 {
				t.Fatalf("invalid type %q: err=%v SQL calls=%d", customerType, err, len(db.args))
			}
		})
	}
}

func TestInsertOrderAcceptsCompanyType(t *testing.T) {
	record := orderRecordForRepositoryTest(t)
	record.Customer.CustomerType = OrderCustomerTypeCompany
	row := orderRowForRepositoryTest(record, 72)
	db := &customerDBDouble{rows: []pgx.Row{row}}
	order, err := (&TransactionStore{db: db}).InsertOrder(context.Background(), record)
	if err != nil || order.CustomerType == nil || *order.CustomerType != OrderCustomerTypeCompany || len(db.args) != 1 {
		t.Fatalf("Company insert: order=%+v err=%v SQL calls=%d", order.CustomerType, err, len(db.args))
	}
}

func TestSharedOrderProjectionAndNullableHistoricalCustomerType(t *testing.T) {
	columns := strings.Split(strings.TrimSpace(orderReturningColumns), ",")
	if len(columns) != 28 || strings.TrimSpace(columns[27]) != "customer_type::text" {
		t.Fatalf("shared projection columns=%d last=%q", len(columns), strings.TrimSpace(columns[len(columns)-1]))
	}
	for _, query := range []string{insertOrderSQL, getOrderSQL, listOrdersByCustomerSQL,
		listOrdersByCompanySQL, listOrdersByCreatorSQL, getClientOrderByCustomerSQL,
		getClientOrderByCompanySQL, getClientOrderByCreatorSQL} {
		if !strings.Contains(query, orderReturningColumns) {
			t.Fatalf("missing shared projection: %s", query)
		}
	}
	record := orderRecordForRepositoryTest(t)
	row := orderRowForRepositoryTest(record, 71).(customerRow)
	if len(row.values) != len(columns) {
		t.Fatalf("scan fixture columns=%d projection=%d", len(row.values), len(columns))
	}
	order, err := scanOrder(row)
	if err != nil || order.CustomerType == nil || *order.CustomerType != record.Customer.CustomerType {
		t.Fatalf("typed shared scanner=%+v err=%v", order.CustomerType, err)
	}
	row.values[27] = nil
	order, err = scanOrder(row)
	if err != nil || order.CustomerType != nil {
		t.Fatalf("legacy replay NULL scanner=%+v err=%v", order.CustomerType, err)
	}
}

func TestInsertOrderItemsSortsAndPreservesSnapshots(t *testing.T) {
	first := orderItemRecordForRepositoryTest(t, 8, "REF-8", nil, nil)
	detail, origin := "Détail 2", "CH"
	second := orderItemRecordForRepositoryTest(t, 2, "REF-2", &detail, &origin)
	db := &customerDBDouble{rows: []pgx.Row{
		orderItemRowForRepositoryTest(second, 81, 70),
		orderItemRowForRepositoryTest(first, 82, 70),
	}}
	items, err := (&TransactionStore{db: db}).InsertOrderItems(context.Background(), 70, []CreateOrderItemRecord{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || *items[0].ProductID != 2 || *items[1].ProductID != 8 {
		t.Fatalf("ordre Items incorrect: %+v", items)
	}
	if items[0].ProductDetail == nil || items[0].ProductOrigin == nil || items[1].ProductDetail != nil || items[1].ProductOrigin != nil {
		t.Fatalf("snapshots NULL incorrects: %+v", items)
	}
	if items[0].PricingModel != LinePricingModelLegacy || items[0].PackageWeightKG != nil {
		t.Fatalf("snapshot pricing incorrect: %+v", items[0])
	}
	if !reflect.DeepEqual(db.args[0][:5], []any{int64(70), int64(2), "REF-2", "Produit REF-2", &detail}) ||
		db.args[0][5] != "1.250" || db.args[0][6] != int32(199) || db.args[0][7] != "249" ||
		db.args[0][10] != "8.10" || db.args[0][11] != "248.750" ||
		db.args[0][12] != LinePricingModelLegacy || db.args[0][13] != (*string)(nil) {
		t.Fatalf("arguments Item incorrects: %#v", db.args[0])
	}
	if !reflect.DeepEqual([]any{db.args[0][1], db.args[1][1]}, []any{int64(2), int64(8)}) {
		t.Fatalf("ordre SQL Product incorrect: %#v", db.args)
	}
}

func TestInsertOrderItemsStopsOnDatabaseError(t *testing.T) {
	private := errors.New("private item database detail")
	record := orderItemRecordForRepositoryTest(t, 2, "REF-2", nil, nil)
	db := &customerDBDouble{rows: []pgx.Row{customerRow{err: private}}}
	items, err := (&TransactionStore{db: db}).InsertOrderItems(context.Background(), 70, []CreateOrderItemRecord{record})
	if items != nil || !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
		t.Fatalf("erreur Item incorrecte: items=%v err=%v", items, err)
	}
}

func TestInsertCreatedEventUsesRealActor(t *testing.T) {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	actorID := int64(19)
	db := &customerDBDouble{rows: []pgx.Row{customerRow{values: []any{int64(91), int64(70), "CREATED", &actorID, now}}}}
	event, err := (&TransactionStore{db: db}).InsertCreatedEvent(context.Background(), 70, actorID)
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != 91 || event.OrderID != 70 || event.EventType != OrderEventCreated || event.CreatedByUserID == nil || *event.CreatedByUserID != actorID {
		t.Fatalf("Event incorrect: %+v", event)
	}
	if !reflect.DeepEqual(db.args[0], []any{int64(70), OrderEventCreated, actorID}) {
		t.Fatalf("arguments Event incorrects: %#v", db.args[0])
	}
}

func TestMapOrderWriteErrorDistinguishesConstraints(t *testing.T) {
	private := errors.New("private write detail")
	tests := []struct {
		name  string
		cause error
		want  error
	}{
		{"idempotency", &pgconn.PgError{Code: "23505", ConstraintName: "uq_orders_customer_idempotency_key"}, ErrIdempotencyKeyConflict},
		{"order number", &pgconn.PgError{Code: "23505", ConstraintName: "orders_order_number_key"}, ErrOrderNumberConflict},
		{"other unique", &pgconn.PgError{Code: "23505", ConstraintName: "other_unique"}, nil},
		{"product FK", &pgconn.PgError{Code: "23503", ConstraintName: "fk_order_item_product"}, ErrProductNotFound},
		{"private", private, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := mapOrderWriteError("write", test.cause)
			if test.want != nil && !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.want == nil && (errors.Is(err, ErrIdempotencyKeyConflict) || errors.Is(err, ErrOrderNumberConflict)) {
				t.Fatalf("contrainte mal classée: %v", err)
			}
			if !errors.Is(err, test.cause) || strings.Contains(err.Error(), "private write detail") {
				t.Fatalf("cause perdue ou exposée: %v", err)
			}
		})
	}
}

func orderRecordForRepositoryTest(t *testing.T) CreateOrderRecord {
	t.Helper()
	name, email := "Client Test", "client@example.invalid"
	var hash [32]byte
	hash[0] = 0x42
	return CreateOrderRecord{
		OrderNumber: "FS-20260906-ABC123",
		Customer: ResolvedCustomer{
			CustomerUserID: 10, CreatedByUserID: 10, CustomerType: OrderCustomerTypeIndividual, PaymentMode: PaymentModeDelivery,
			CustomerName: &name, CustomerEmail: &email,
			DeliveryAddress: "Rue 1", DeliveryPostalCode: "1000",
			DeliveryLocality: "Lausanne", DeliveryCountry: "CH",
		},
		Status: OrderStatusPending, PaymentStatus: PaymentStatusPending,
		PlannedDeliveryDate: time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC),
		IdempotencyKey:      "key", IdempotencyRequestHash: hash,
		TotalHTExact:      persistedExactForRepositoryTest(t, "24.875", maxTotalMilliCents),
		TotalHT:           persistedCentsForRepositoryTest(t, 25),
		TotalVAT:          persistedCentsForRepositoryTest(t, 2),
		CashRounding:      -2,
		TotalTTC:          persistedCentsForRepositoryTest(t, 25),
		TTCRoundingPolicy: TTCRoundingPolicyCash005,
	}
}

func orderItemRecordForRepositoryTest(t *testing.T, productID int64, reference string, detail, origin *string) CreateOrderItemRecord {
	t.Helper()
	quantity := mustCheckoutQuantity(t, "1.250")
	vat, err := ParseVATRate("8.10")
	if err != nil {
		t.Fatal(err)
	}
	return CreateOrderItemRecord{
		ProductID: productID, ProductReference: reference, ProductName: "Produit " + reference,
		ProductDetail: detail, ProductOrigin: origin, ProductUnit: "KG",
		Quantity: quantity, UnitPrice: UnitPriceCents(199), VATRate: vat,
		LineHTExact:  persistedExactForRepositoryTest(t, "248.750", maxLineMilliCents),
		LineTotal:    persistedCentsForRepositoryTest(t, 249),
		PricingModel: LinePricingModelLegacy,
	}
}

func orderRowForRepositoryTest(record CreateOrderRecord, id int64) pgx.Row {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	key := record.IdempotencyKey
	return customerRow{values: []any{
		id, record.OrderNumber, record.Customer.CustomerUserID, record.Customer.CompanyID,
		record.Customer.CreatedByUserID, string(record.Status), string(record.Customer.PaymentMode),
		string(record.PaymentStatus), record.PlannedDeliveryDate, record.Customer.CustomerNumber,
		record.Customer.CustomerName, record.Customer.CustomerEmail, record.Customer.CustomerPhone,
		record.Customer.DeliveryAddress, record.Customer.DeliveryPostalCode,
		record.Customer.DeliveryLocality, record.Customer.DeliveryCountry, now, now, &key,
		record.IdempotencyRequestHash[:], record.TotalHTExact.PostgreSQLString(),
		record.TotalHT.PostgreSQLString(), record.TotalVAT.PostgreSQLString(), int16(record.CashRounding),
		record.TotalTTC.PostgreSQLString(), string(record.TTCRoundingPolicy), pointerString(string(record.Customer.CustomerType)),
	}}
}

func orderItemRowForRepositoryTest(record CreateOrderItemRecord, id, orderID int64) pgx.Row {
	now := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	productID := record.ProductID
	return customerRow{values: []any{
		id, orderID, &productID, record.ProductReference, record.ProductName,
		record.ProductDetail, record.Quantity.PostgreSQLString(), int32(record.UnitPrice),
		record.LineTotal.PostgreSQLString(), now, record.ProductOrigin, record.ProductUnit,
		record.VATRate.PostgreSQLString(), record.LineHTExact.PostgreSQLString(),
		string(record.PricingModel), record.PackageWeightKG,
	}}
}

func persistedExactForRepositoryTest(t *testing.T, text string, maximum *big.Int) ExactAmount {
	t.Helper()
	amount, err := parsePersistedExactAmount(text, maximum)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func persistedCentsForRepositoryTest(t *testing.T, value int64) Cents {
	t.Helper()
	amount, err := newCents(big.NewInt(value))
	if err != nil {
		t.Fatal(err)
	}
	return amount
}
