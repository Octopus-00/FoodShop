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
