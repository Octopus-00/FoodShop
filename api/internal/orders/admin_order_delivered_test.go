package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	"foodshop/api/internal/packaging"
)

func TestMarkOrderDeliveredRejectsMalformedArgumentsBeforeTransaction(t *testing.T) {
	service := NewAdminOrderDeliveredService(nil)
	for _, test := range []struct {
		actor, order int64
		expected     time.Time
	}{
		{0, 1, time.Now()},
		{1, 0, time.Now()},
		{1, 1, time.Time{}},
	} {
		if err := service.MarkOrderDelivered(context.Background(), test.actor, test.order, AdminOrderDeliveredRequest{ExpectedUpdatedAt: test.expected}); !errors.Is(err, ErrMalformedOrder) {
			t.Fatalf("arguments %+v: %v", test, err)
		}
	}
}

var _ AdminOrderDeliveredMarker = (*AdminOrderDeliveredService)(nil)

func TestMatchDeliveredPackagingUsesServerOrderAndRequiresEveryActiveType(t *testing.T) {
	types := []packaging.Type{{ID: 9, SortOrder: 1}, {ID: 3, SortOrder: 2}}
	ordered, err := matchDeliveredPackaging(types, []DeliveredPackaging{{PackagingTypeID: 3, DeliveredQuantity: 1}, {PackagingTypeID: 9, ReturnedQuantity: 2}})
	if err != nil || ordered[0].PackagingTypeID != 9 || ordered[1].PackagingTypeID != 3 {
		t.Fatalf("ordered=%+v err=%v", ordered, err)
	}
	for _, invalid := range [][]DeliveredPackaging{
		{{PackagingTypeID: 9}},
		{{PackagingTypeID: 9}, {PackagingTypeID: 12}},
		{{PackagingTypeID: 9}, {PackagingTypeID: 9}},
	} {
		if _, err := matchDeliveredPackaging(types, invalid); !errors.Is(err, ErrInvalidPackaging) {
			t.Fatalf("invalid=%+v err=%v", invalid, err)
		}
	}
}

func TestDeliveredPackagingShape(t *testing.T) {
	for _, invalid := range [][]DeliveredPackaging{
		{{PackagingTypeID: 0}},
		{{PackagingTypeID: 1, DeliveredQuantity: -1}},
		{{PackagingTypeID: 1, ReturnedQuantity: -1}},
		{{PackagingTypeID: 1}, {PackagingTypeID: 1}},
	} {
		if !invalidDeliveredPackagingShape(invalid) {
			t.Fatalf("accepted=%+v", invalid)
		}
	}
	if invalidDeliveredPackagingShape([]DeliveredPackaging{{PackagingTypeID: 1, DeliveredQuantity: 14, ReturnedQuantity: 17}}) {
		t.Fatal("return greater than delivery was refused")
	}
}
