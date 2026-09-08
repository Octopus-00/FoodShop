package orders

import (
	"context"
	"errors"
	"testing"
)

type clientOrderStoreDouble struct {
	ownership clientOrderOwnership
	filter    ClientOrderFilter
	id        int64
	page      ClientOrderPage
	detail    ClientOrderDetail
	err       error
}

func (store *clientOrderStoreDouble) ListClientOrders(_ context.Context, ownership clientOrderOwnership, filter ClientOrderFilter) (ClientOrderPage, error) {
	store.ownership, store.filter = ownership, filter
	return store.page, store.err
}
func (store *clientOrderStoreDouble) FindClientOrder(_ context.Context, ownership clientOrderOwnership, id int64) (ClientOrderDetail, error) {
	store.ownership, store.id = ownership, id
	return store.detail, store.err
}

func TestClientOrderServiceSelectsExhaustiveOwnership(t *testing.T) {
	tests := []struct {
		name     string
		identity ClientOrderIdentity
		scope    clientOrderScope
		wantErr  error
	}{
		{"individual", ClientOrderIdentity{UserID: 7, Role: "USER", CustomerType: "INDIVIDUAL"}, clientOrdersByCustomer, nil},
		{"company", ClientOrderIdentity{UserID: 8, Role: "USER", CustomerType: "COMPANY"}, clientOrdersByCompanyMainAccount, nil},
		{"employee", ClientOrderIdentity{UserID: 9, Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, clientOrdersByCreator, nil},
		{"admin", ClientOrderIdentity{UserID: 10, Role: "ADMIN", CustomerType: "INDIVIDUAL"}, 0, ErrClientOrdersForbidden},
		{"invalid", ClientOrderIdentity{}, 0, ErrClientOrdersForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &clientOrderStoreDouble{}
			_, err := NewClientOrderService(store).List(context.Background(), test.identity, ClientOrderFilter{Page: 1, Limit: 40})
			if !errors.Is(err, test.wantErr) || test.wantErr == nil && (store.ownership.Scope != test.scope || store.ownership.UserID != test.identity.UserID) {
				t.Fatalf("ownership=%+v err=%v", store.ownership, err)
			}
		})
	}
}

func TestClientOrderEmployeeDetailUsesCreatorWithoutPermission(t *testing.T) {
	store := &clientOrderStoreDouble{detail: ClientOrderDetail{Order: Order{ID: 42}}}
	detail, err := NewClientOrderService(store).Get(context.Background(), ClientOrderIdentity{UserID: 9, Role: "EMPLOYEE"}, 42)
	if err != nil || detail.Order.ID != 42 || store.ownership.Scope != clientOrdersByCreator || store.id != 42 {
		t.Fatalf("detail=%+v ownership=%+v err=%v", detail, store.ownership, err)
	}
}
