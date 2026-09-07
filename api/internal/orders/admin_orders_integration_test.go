package orders

import (
	"context"
	"fmt"
	"testing"
)

func TestAdminOrderRepositoryPaginationAndFilterPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	created := make([]Order, 0, 3)
	for index := int64(1); index <= 3; index++ {
		record := fixture.orderRecord(t, fmt.Sprintf("admin-list-%d-%d", fixture.stamp, index), fixture.ownerID, index+100)
		if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			order, err := store.InsertOrder(ctx, record)
			if err == nil {
				created = append(created, order)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	repository := NewAdminOrderRepository(fixture.pool)
	status := OrderStatusPending
	first, err := repository.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 2, Status: &status})
	if err != nil {
		t.Fatal(err)
	}
	if first.Total < 3 || len(first.Items) != 2 || first.Items[0].ID != created[2].ID || first.Items[1].ID != created[1].ID {
		t.Fatalf("first=%+v", first)
	}
	second, err := repository.ListAdminOrders(ctx, AdminOrderFilter{Page: 2, Limit: 2, Status: &status})
	if err != nil {
		t.Fatal(err)
	}
	foundOldest := false
	for _, item := range second.Items {
		if item.ID == created[0].ID {
			foundOldest = true
		}
	}
	if !foundOldest {
		t.Fatalf("oldest fixture missing from second page: %+v", second)
	}
	beyond, err := repository.ListAdminOrders(ctx, AdminOrderFilter{Page: 1_000_000, Limit: 40, Status: &status})
	if err != nil || beyond.Items == nil || len(beyond.Items) != 0 {
		t.Fatalf("beyond=%+v err=%v", beyond, err)
	}
}
