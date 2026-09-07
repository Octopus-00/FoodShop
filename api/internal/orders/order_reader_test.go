package orders

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type orderReaderDBDouble struct {
	row        pgx.Row
	rows       []pgx.Rows
	queryErr   error
	queries    []string
	queryArgs  [][]any
	rowQueries []string
	rowArgs    [][]any
}

func (*orderReaderDBDouble) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	panic("unexpected Exec")
}

func (db *orderReaderDBDouble) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	db.queries = append(db.queries, sql)
	db.queryArgs = append(db.queryArgs, append([]any(nil), args...))
	if db.queryErr != nil {
		return nil, db.queryErr
	}
	if len(db.rows) == 0 {
		return nil, errors.New("unexpected Query")
	}
	rows := db.rows[0]
	db.rows = db.rows[1:]
	return rows, nil
}

func (db *orderReaderDBDouble) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	db.rowQueries = append(db.rowQueries, sql)
	db.rowArgs = append(db.rowArgs, append([]any(nil), args...))
	return db.row
}

type orderRowsDouble struct {
	values  [][]any
	current int
	err     error
	closed  bool
}

func newOrderRows(values ...[]any) *orderRowsDouble {
	return &orderRowsDouble{values: values, current: -1}
}

func (rows *orderRowsDouble) Close()                                  { rows.closed = true }
func (rows *orderRowsDouble) Err() error                              { return rows.err }
func (*orderRowsDouble) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (*orderRowsDouble) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (*orderRowsDouble) RawValues() [][]byte                          { return nil }
func (*orderRowsDouble) Conn() *pgx.Conn                              { return nil }
func (rows *orderRowsDouble) Values() ([]any, error)                  { return rows.values[rows.current], nil }
func (rows *orderRowsDouble) Next() bool {
	rows.current++
	if rows.current >= len(rows.values) {
		rows.closed = true
		return false
	}
	return true
}
func (rows *orderRowsDouble) Scan(destinations ...any) error {
	return (customerRow{values: rows.values[rows.current]}).Scan(destinations...)
}

func TestGetOrderMapsHistoricalNullIdempotency(t *testing.T) {
	record := orderRecordForRepositoryTest(t)
	values := orderRowForRepositoryTest(record, 71).(customerRow).values
	values[19], values[20] = nil, nil
	db := &orderReaderDBDouble{row: customerRow{values: values}}
	order, err := (&TransactionStore{db: db}).GetOrder(context.Background(), 71)
	if err != nil {
		t.Fatal(err)
	}
	if order.ID != 71 || order.IdempotencyKey != nil {
		t.Fatalf("Order historique incorrecte: %+v", order)
	}
	if _, valid := order.IdempotencyRequestHash.Value(); valid {
		t.Fatal("hash SQL NULL transformé en valeur")
	}
	if len(db.rowQueries) != 1 || !strings.Contains(db.rowQueries[0], "WHERE id = $1") || !reflect.DeepEqual(db.rowArgs[0], []any{int64(71)}) {
		t.Fatalf("GetOrder SQL incorrect: %q %#v", db.rowQueries, db.rowArgs)
	}
}

func TestGetOrderErrors(t *testing.T) {
	private := errors.New("private get order detail")
	for _, test := range []struct {
		name string
		row  pgx.Row
		want error
	}{
		{"absent", customerRow{err: pgx.ErrNoRows}, ErrOrderNotFound},
		{"database", customerRow{err: private}, private},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &orderReaderDBDouble{row: test.row}
			_, err := (&TransactionStore{db: db}).GetOrder(context.Background(), 1)
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v attendue=%v", err, test.want)
			}
			if test.name == "database" && strings.Contains(err.Error(), private.Error()) {
				t.Fatalf("détail SQL exposé: %v", err)
			}
		})
	}
}

func TestGetOrderItemsPreservesNullAndOrder(t *testing.T) {
	firstRecord := orderItemRecordForRepositoryTest(t, 4, "REF-4", nil, nil)
	secondRecord := orderItemRecordForRepositoryTest(t, 5, "REF-5", nil, nil)
	first := orderItemRowForRepositoryTest(firstRecord, 10, 7).(customerRow).values
	second := orderItemRowForRepositoryTest(secondRecord, 11, 7).(customerRow).values
	first[2] = nil // Product historique supprimé : snapshots toujours présents.
	rows := newOrderRows(first, second)
	db := &orderReaderDBDouble{rows: []pgx.Rows{rows}}
	items, err := (&TransactionStore{db: db}).GetOrderItems(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != 10 || items[0].ProductID != nil || items[0].ProductReference != "REF-4" || items[1].ID != 11 {
		t.Fatalf("Items incorrects: %+v", items)
	}
	if !strings.Contains(db.queries[0], "ORDER BY id ASC") || !reflect.DeepEqual(db.queryArgs[0], []any{int64(7)}) || !rows.closed {
		t.Fatal("ordre, paramètres ou fermeture Items incorrects")
	}
}

func TestGetOrderEventsUsesChronologicalOrder(t *testing.T) {
	rows := newOrderRows(
		[]any{int64(1), int64(7), "CREATED", (*int64)(nil), nil, nil, nil, nil, nil, nil, readerTestTime()},
		[]any{int64(2), int64(7), "ITEM_ADDED", pointerInt64(9), pointerInt64(20), pointerInt64(30), pointerString("REF-30"), pointerString("Produit 30"), nil, pointerString("2.500"), readerTestTime()},
		[]any{int64(3), int64(7), "ITEM_UPDATED", pointerInt64(9), pointerInt64(20), pointerInt64(30), pointerString("REF-30"), pointerString("Produit 30"), pointerString("2.500"), pointerString("5.000"), readerTestTime()},
		[]any{int64(4), int64(7), "ITEM_REMOVED", pointerInt64(9), pointerInt64(20), pointerInt64(30), pointerString("REF-30"), pointerString("Produit 30"), pointerString("5.000"), nil, readerTestTime()},
	)
	db := &orderReaderDBDouble{rows: []pgx.Rows{rows}}
	events, err := (&TransactionStore{db: db}).GetOrderEvents(context.Background(), 7)
	if err != nil || len(events) != 4 ||
		events[0].EventType != OrderEventCreated || events[0].CreatedByUserID != nil ||
		events[1].EventType != OrderEventItemAdded ||
		events[2].EventType != OrderEventItemUpdated ||
		events[3].EventType != OrderEventItemRemoved ||
		events[1].Item == nil || events[1].Item.QuantityBefore != nil || events[1].Item.QuantityAfter.PostgreSQLString() != "2.500" ||
		events[2].Item == nil || events[2].Item.QuantityBefore.PostgreSQLString() != "2.500" || events[2].Item.QuantityAfter.PostgreSQLString() != "5.000" ||
		events[3].Item == nil || events[3].Item.QuantityBefore.PostgreSQLString() != "5.000" || events[3].Item.QuantityAfter != nil {
		t.Fatalf("Events incorrects: %+v err=%v", events, err)
	}
	if !strings.Contains(db.queries[0], "ORDER BY created_at ASC, id ASC") {
		t.Fatalf("ordre Events incorrect: %s", db.queries[0])
	}
}

func TestOrderListsUseOwnershipPaginationAndStableOrder(t *testing.T) {
	record := orderRecordForRepositoryTest(t)
	orderValues := orderRowForRepositoryTest(record, 80).(customerRow).values
	tests := []struct {
		name       string
		call       func(*TransactionStore) ([]Order, error)
		whereField string
	}{
		{"customer", func(store *TransactionStore) ([]Order, error) {
			return store.ListByCustomer(context.Background(), 9, OrderPage{Limit: 20, Offset: 40})
		}, "customer_user_id"},
		{"company", func(store *TransactionStore) ([]Order, error) {
			return store.ListByCompany(context.Background(), 9, OrderPage{Limit: 20, Offset: 40})
		}, "company_id"},
		{"creator", func(store *TransactionStore) ([]Order, error) {
			return store.ListByCreator(context.Background(), 9, OrderPage{Limit: 20, Offset: 40})
		}, "created_by_user_id"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := &orderReaderDBDouble{rows: []pgx.Rows{newOrderRows(orderValues)}}
			orders, err := test.call(&TransactionStore{db: db})
			if err != nil || len(orders) != 1 || orders[0].ID != 80 {
				t.Fatalf("liste=%+v err=%v", orders, err)
			}
			query := db.queries[0]
			if !strings.Contains(query, "WHERE "+test.whereField+" = $1") ||
				!strings.Contains(query, "ORDER BY created_at DESC, id DESC") ||
				!reflect.DeepEqual(db.queryArgs[0], []any{int64(9), 20, 40}) {
				t.Fatalf("SQL liste incorrect: %s %#v", query, db.queryArgs)
			}
		})
	}
}

func TestOrderListRejectsInvalidTechnicalPage(t *testing.T) {
	store := &TransactionStore{db: &orderReaderDBDouble{}}
	for _, page := range []OrderPage{{Limit: 0}, {Limit: -1}, {Limit: 1, Offset: -1}} {
		if _, err := store.ListByCustomer(context.Background(), 1, page); !errors.Is(err, ErrInvalidOrderPage) {
			t.Fatalf("page acceptée: %+v err=%v", page, err)
		}
	}
}

func TestOrderRowsErrorIsNeutral(t *testing.T) {
	private := errors.New("private rows detail")
	rows := newOrderRows()
	rows.err = private
	db := &orderReaderDBDouble{rows: []pgx.Rows{rows}}
	_, err := (&TransactionStore{db: db}).GetOrderItems(context.Background(), 1)
	if !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
		t.Fatalf("erreur Rows incorrecte: %v", err)
	}
}

func TestOrderQueryErrorIsNeutral(t *testing.T) {
	private := errors.New("private query detail")
	db := &orderReaderDBDouble{queryErr: private}
	_, err := (&TransactionStore{db: db}).ListByCreator(context.Background(), 1, OrderPage{Limit: 10})
	if !errors.Is(err, private) || strings.Contains(err.Error(), private.Error()) {
		t.Fatalf("erreur Query incorrecte: %v", err)
	}
}

func pointerInt64(value int64) *int64 { return &value }

func readerTestTime() time.Time { return time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC) }
