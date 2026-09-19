package orders

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestListAdminOrdersUsesTwoQueriesAndPreservesProjectionOrder(t *testing.T) {
	now := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)
	company := "Entreprise snapshot"
	rows := newOrderRows(
		[]any{int64(12), "FS-20260907-BBBBBB", "COMPANY", company, &company, "PENDING", "INVOICE", "PENDING", "1513", now, now},
		[]any{int64(11), "FS-20260907-AAAAAA", "INDIVIDUAL", "Client snapshot", (*string)(nil), "DELIVERED", "DELIVERY", "PAID", "6551", now.Add(-time.Hour), now},
	)
	db := &orderReaderDBDouble{row: customerRow{values: []any{int64(42)}}, rows: []pgx.Rows{rows}}
	status := OrderStatusPending
	page, err := NewAdminOrderRepository(db).ListAdminOrders(context.Background(), AdminOrderFilter{Page: 2, Limit: 10, Status: &status})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 42 || len(page.Items) != 2 || page.Items[0].ID != 12 || page.Items[0].CompanyName == nil || page.Items[1].CompanyName != nil {
		t.Fatalf("page=%+v", page)
	}
	if page.Items[0].TotalTTC.PostgreSQLString() != "1513" || page.Items[1].TotalTTC.PostgreSQLString() != "6551" {
		t.Fatal("totals not exact")
	}
	if len(db.rowQueries) != 1 || len(db.queries) != 1 || !strings.Contains(db.queries[0], "ORDER BY created_at DESC, id DESC") {
		t.Fatalf("queries=%v %v", db.rowQueries, db.queries)
	}
	for _, projection := range []string{listAdminOrdersSQL, adminOrdersProjectionSQL} {
		if !strings.Contains(projection, "customer_type::text") || !strings.Contains(projection, "CASE WHEN customer_type='COMPANY' THEN customer_name ELSE NULL END") || strings.Contains(projection, "CASE WHEN company_id IS NULL") {
			t.Fatalf("Admin historical projection=%s", projection)
		}
	}
	if !reflect.DeepEqual(db.queryArgs[0], []any{"PENDING", int64(10), 10}) {
		t.Fatalf("args=%#v", db.queryArgs[0])
	}
}

func TestListAdminOrdersEmptyAndFilterValidation(t *testing.T) {
	db := &orderReaderDBDouble{row: customerRow{values: []any{int64(0)}}, rows: []pgx.Rows{newOrderRows()}}
	page, err := NewAdminOrderRepository(db).ListAdminOrders(context.Background(), AdminOrderFilter{Page: 5, Limit: 40})
	if err != nil || page.Total != 0 || page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	invalid := OrderStatus("UNKNOWN")
	for _, filter := range []AdminOrderFilter{{Page: 0, Limit: 40}, {Page: 1, Limit: 101}, {Page: 1, Limit: 40, Status: &invalid}} {
		if _, err := NewAdminOrderRepository(db).ListAdminOrders(context.Background(), filter); err != ErrInvalidAdminOrderFilter {
			t.Fatalf("filter=%+v err=%v", filter, err)
		}
	}
}

func TestAdminOrderRepositorySearchAndCursorQueries(t *testing.T) {
	now := time.Date(2026, 9, 19, 10, 0, 0, 0, time.UTC)
	row := func(id int64) []any {
		return []any{id, "FS-20260919-ABC123", "INDIVIDUAL", "A%_\\B", (*string)(nil),
			"PENDING", "DELIVERY", "PENDING", "100", now, now}
	}
	status := OrderStatusPending
	legacy := &orderReaderDBDouble{row: customerRow{values: []any{int64(1)}}, rows: []pgx.Rows{newOrderRows(row(3))}}
	page, err := NewAdminOrderRepository(legacy).ListAdminOrders(context.Background(), AdminOrderFilter{
		Page: 1, Limit: 2, Status: &status, Query: `A%_\B`,
	})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || len(legacy.rowQueries) != 1 || len(legacy.queries) != 1 ||
		!strings.Contains(legacy.queries[0], "OFFSET $4 LIMIT $5") ||
		!reflect.DeepEqual(legacy.queryArgs[0], []any{"PENDING", `A\%\_\\B%`, `%A\%\_\\B%`, int64(0), 2}) {
		t.Fatalf("legacy=%+v queries=%v args=%#v err=%v", page, legacy.queries, legacy.queryArgs, err)
	}
	first := &orderReaderDBDouble{rows: []pgx.Rows{newOrderRows(row(3), row(2), row(1))}}
	cursor, err := NewAdminOrderRepository(first).ListAdminOrdersCursor(context.Background(), AdminOrderCursorFilter{
		Limit: 2, Status: &status, Query: "Client", Direction: AdminOrderCursorNext,
	})
	if err != nil || len(cursor.Items) != 2 || !cursor.HasNext || cursor.HasPrevious || len(first.rowQueries) != 0 ||
		strings.Contains(first.queries[0], "OFFSET") || !strings.Contains(first.queries[0], "(created_at, id) <") ||
		first.queryArgs[0][5] != 3 {
		t.Fatalf("cursor=%+v queries=%v args=%#v err=%v", cursor, first.queries, first.queryArgs, err)
	}
	anchor := &AdminOrderCursorPosition{CreatedAt: now, ID: 1}
	previous := &orderReaderDBDouble{rows: []pgx.Rows{newOrderRows(row(2), row(3))}}
	cursor, err = NewAdminOrderRepository(previous).ListAdminOrdersCursor(context.Background(), AdminOrderCursorFilter{
		Limit: 2, Anchor: anchor, Direction: AdminOrderCursorPrevious,
	})
	if err != nil || len(cursor.Items) != 2 || cursor.Items[0].ID != 3 || cursor.Items[1].ID != 2 ||
		cursor.HasPrevious || !cursor.HasNext || len(previous.rowQueries) != 0 ||
		strings.Contains(previous.queries[0], "OFFSET") || !strings.Contains(previous.queries[0], "ORDER BY created_at ASC, id ASC") {
		t.Fatalf("previous=%+v queries=%v err=%v", cursor, previous.queries, err)
	}
}
