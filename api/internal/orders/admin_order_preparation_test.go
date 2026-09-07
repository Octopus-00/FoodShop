package orders

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStartOrderPreparationRejectsMalformedArgumentsBeforeTransaction(t *testing.T) {
	service := NewAdminOrderPreparationService(nil)
	for _, test := range []struct {
		actor, order int64
		expected     time.Time
	}{
		{0, 1, time.Now()},
		{1, 0, time.Now()},
		{1, 1, time.Time{}},
	} {
		if err := service.StartOrderPreparation(context.Background(), test.actor, test.order, test.expected); !errors.Is(err, ErrMalformedOrder) {
			t.Fatalf("arguments %+v: %v", test, err)
		}
	}
}

var _ AdminOrderPreparationStarter = (*AdminOrderPreparationService)(nil)
