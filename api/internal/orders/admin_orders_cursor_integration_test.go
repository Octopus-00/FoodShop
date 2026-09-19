package orders

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// La fixture crée et migre une base temporaire PostgreSQL ; foodshop reste intacte.
func TestAdminOrdersCursorAndLiteralSearchPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t)
	ctx := context.Background()
	owner := fixture.createUser(t, "orders-owner", "INDIVIDUAL", "USER")
	base := time.Date(2026, 9, 19, 10, 0, 0, 0, time.UTC)
	ids := make([]int64, 0, 5)
	for index := 0; index < 5; index++ {
		id, _ := fixture.createInvoice(t, owner, nil, owner, "100")
		if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET created_at=$2,customer_name=$3,customer_type='INDIVIDUAL' WHERE id=$1`, id, base, fmt.Sprintf("Client %d", index)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	repository := NewAdminOrderRepository(fixture.pool)
	first, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Direction: AdminOrderCursorNext})
	if err != nil || len(first.Items) != 2 || first.Items[0].ID != ids[4] || first.Items[1].ID != ids[3] ||
		!first.HasNext || first.HasPrevious {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	anchor := &AdminOrderCursorPosition{CreatedAt: first.Items[1].CreatedAt, ID: first.Items[1].ID}
	second, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Anchor: anchor, Direction: AdminOrderCursorNext})
	if err != nil || len(second.Items) != 2 || second.Items[0].ID != ids[2] || second.Items[1].ID != ids[1] ||
		!second.HasNext || !second.HasPrevious {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	backAnchor := &AdminOrderCursorPosition{CreatedAt: second.Items[0].CreatedAt, ID: second.Items[0].ID}
	back, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Anchor: backAnchor, Direction: AdminOrderCursorPrevious})
	if err != nil || len(back.Items) != 2 || back.Items[0].ID != ids[4] || back.Items[1].ID != ids[3] ||
		back.HasPrevious || !back.HasNext {
		t.Fatalf("back=%+v err=%v", back, err)
	}
	lastAnchor := &AdminOrderCursorPosition{CreatedAt: second.Items[1].CreatedAt, ID: second.Items[1].ID}
	last, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Anchor: lastAnchor, Direction: AdminOrderCursorNext})
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != ids[0] || last.HasNext || !last.HasPrevious {
		t.Fatalf("last=%+v err=%v", last, err)
	}
	fromLast := &AdminOrderCursorPosition{CreatedAt: last.Items[0].CreatedAt, ID: last.Items[0].ID}
	backToSecond, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Anchor: fromLast, Direction: AdminOrderCursorPrevious})
	if err != nil || len(backToSecond.Items) != 2 || backToSecond.Items[0].ID != ids[2] || backToSecond.Items[1].ID != ids[1] ||
		!backToSecond.HasPrevious || !backToSecond.HasNext {
		t.Fatalf("back to second=%+v err=%v", backToSecond, err)
	}
	newID, _ := fixture.createInvoice(t, owner, nil, owner, "100")
	if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET created_at=$2,customer_type='INDIVIDUAL' WHERE id=$1`, newID, base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	afterInsert, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 2, Anchor: anchor, Direction: AdminOrderCursorNext})
	if err != nil || len(afterInsert.Items) != 2 || afterInsert.Items[0].ID != ids[2] || afterInsert.Items[1].ID != ids[1] {
		t.Fatalf("after insert=%+v err=%v", afterInsert, err)
	}
	for _, name := range []string{"Percent%Name", "Under_score", `Back\slash`, "O'Reilly", "Élodie", "İpek", "東京商店"} {
		id, _ := fixture.createInvoice(t, owner, nil, owner, "100")
		if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET customer_name=$2,customer_type='INDIVIDUAL' WHERE id=$1`, id, name); err != nil {
			t.Fatal(err)
		}
	}

	for _, test := range []struct {
		name, query string
		want        int64
	}{
		{"number prefix", "fs-20260915-", 13},
		{"snapshot contains", "client 2", 1},
		{"percent literal", "Percent%", 1},
		{"underscore literal", "Under_", 1},
		{"backslash literal", `Back\`, 1},
		{"apostrophe literal", "O'Re", 1},
		{"quote injection", `' OR 1=1 --`, 0},
		{"union injection", "UNION SELECT", 0},
		{"unicode accent", "Élodie", 1},
		{"unicode dotted I", "İpek", 1},
		{"unicode CJK", "東京", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			legacy, err := repository.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40, Query: test.query})
			if err != nil || legacy.Total != test.want || int64(len(legacy.Items)) != test.want {
				t.Fatalf("legacy q=%q total=%d items=%d err=%v", test.query, legacy.Total, len(legacy.Items), err)
			}
			cursor, err := repository.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 40, Query: test.query, Direction: AdminOrderCursorNext})
			if err != nil || int64(len(cursor.Items)) != test.want {
				t.Fatalf("cursor q=%q items=%d err=%v", test.query, len(cursor.Items), err)
			}
		})
	}
	delivered := OrderStatusDelivered
	filtered, err := repository.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40, Status: &delivered, Query: "Client 2"})
	if err != nil || filtered.Total != 1 {
		t.Fatalf("status+q=%+v err=%v", filtered, err)
	}
}
