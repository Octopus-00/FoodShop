package orders

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestAdminOrdersFilteredSQLBindingsAndCount(t *testing.T) {
	company := OrderCustomerTypeCompany
	status := OrderStatusPending
	location, err := time.LoadLocation(adminOrdersTimezone)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 29, 0, 0, 0, 0, location)
	end := time.Date(2026, 3, 30, 0, 0, 0, 0, location)
	db := &orderReaderDBDouble{row: customerRow{values: []any{int64(2)}}, rows: []pgx.Rows{newOrderRows()}}
	page, err := NewAdminOrderRepository(db).ListAdminOrders(context.Background(), AdminOrderFilter{
		Page: 2, Limit: 10, Status: &status, Query: `A%_\B`, CustomerType: &company,
		CreatedFrom: "2026-03-29", CreatedTo: "2026-03-29",
	})
	if err != nil || page.Total != 2 || len(db.rowQueries) != 1 || len(db.queries) != 1 {
		t.Fatalf("page=%+v err=%v queries=%v/%v", page, err, db.rowQueries, db.queries)
	}
	countArgs := []any{"PENDING", `A\%\_\\B%`, `%A\%\_\\B%`, "COMPANY", start, end}
	listArgs := append(append([]any{}, countArgs...), int64(10), 10)
	if !reflect.DeepEqual(db.rowArgs[0], countArgs) || !reflect.DeepEqual(db.queryArgs[0], listArgs) {
		t.Fatalf("count=%#v list=%#v", db.rowArgs[0], db.queryArgs[0])
	}
	for _, sql := range []string{db.rowQueries[0], db.queries[0]} {
		for _, fragment := range []string{"customer_type = $4::customer_type", "created_at >= $5::timestamptz", "created_at < $6::timestamptz"} {
			if !strings.Contains(sql, fragment) {
				t.Fatalf("missing %q in %s", fragment, sql)
			}
		}
		if strings.Contains(sql, "AT TIME ZONE") || strings.Contains(sql, "created_at::date") || strings.Contains(sql, "customer_type = 'COMPANY'") {
			t.Fatalf("unexpected inline value/function: %s", sql)
		}
	}
	if !strings.Contains(db.queries[0], "OFFSET $7 LIMIT $8") || !strings.Contains(db.queries[0], "ORDER BY created_at DESC, id DESC") {
		t.Fatalf("list SQL=%s", db.queries[0])
	}

	fromOnly := &orderReaderDBDouble{row: customerRow{values: []any{int64(0)}}, rows: []pgx.Rows{newOrderRows()}}
	_, err = NewAdminOrderRepository(fromOnly).ListAdminOrders(context.Background(), AdminOrderFilter{Page: 1, Limit: 40, CreatedFrom: "2026-09-19"})
	if err != nil || !strings.Contains(fromOnly.rowQueries[0], "created_at >= $2::timestamptz") ||
		strings.Contains(fromOnly.rowQueries[0], "created_at <") || !strings.Contains(fromOnly.queries[0], "OFFSET $3 LIMIT $4") {
		t.Fatalf("from-only err=%v SQL=%v", err, fromOnly.rowQueries)
	}
	toOnly := &orderReaderDBDouble{row: customerRow{values: []any{int64(0)}}, rows: []pgx.Rows{newOrderRows()}}
	_, err = NewAdminOrderRepository(toOnly).ListAdminOrders(context.Background(), AdminOrderFilter{Page: 1, Limit: 40, CreatedTo: "2026-09-19"})
	if err != nil || !strings.Contains(toOnly.rowQueries[0], "created_at < $2::timestamptz") ||
		strings.Contains(toOnly.rowQueries[0], "created_at >=") {
		t.Fatalf("to-only err=%v SQL=%v", err, toOnly.rowQueries)
	}
}

func TestAdminOrdersCursorFilteredSQLBindings(t *testing.T) {
	company := OrderCustomerTypeCompany
	status := OrderStatusPending
	anchor := &AdminOrderCursorPosition{CreatedAt: time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC), ID: 42}
	location, err := time.LoadLocation(adminOrdersTimezone)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 10, 25, 0, 0, 0, 0, location)
	end := time.Date(2026, 10, 26, 0, 0, 0, 0, location)
	for _, direction := range []AdminOrderCursorDirection{AdminOrderCursorNext, AdminOrderCursorPrevious} {
		db := &orderReaderDBDouble{rows: []pgx.Rows{newOrderRows()}}
		_, err := NewAdminOrderRepository(db).ListAdminOrdersCursor(context.Background(), AdminOrderCursorFilter{
			Limit: 2, Status: &status, Query: "Client", CustomerType: &company,
			CreatedFrom: "2026-10-25", CreatedTo: "2026-10-25", Anchor: anchor, Direction: direction,
		})
		if err != nil || len(db.rowQueries) != 0 || len(db.queries) != 1 ||
			!reflect.DeepEqual(db.queryArgs[0], []any{"PENDING", "Client%", "%Client%", "COMPANY", start, end, anchor.CreatedAt, anchor.ID, 3}) {
			t.Fatalf("direction=%s err=%v queries=%v args=%#v", direction, err, db.queries, db.queryArgs)
		}
		sql := db.queries[0]
		for _, fragment := range []string{"customer_type = $4::customer_type", "created_at >= $5::timestamptz",
			"created_at < $6::timestamptz", "($7::timestamptz IS NULL OR (created_at, id)", "LIMIT $9"} {
			if !strings.Contains(sql, fragment) {
				t.Fatalf("direction=%s missing=%q SQL=%s", direction, fragment, sql)
			}
		}
		if strings.Contains(sql, "COUNT(") || strings.Contains(sql, "OFFSET") || strings.Contains(sql, "AT TIME ZONE") || strings.Contains(sql, "customer_type = 'COMPANY'") {
			t.Fatalf("invalid cursor SQL=%s", sql)
		}
	}
}
