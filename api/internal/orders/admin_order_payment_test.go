package orders

import "testing"

func TestOrderStatusAllowsPayment(t *testing.T) {
	for _, status := range []OrderStatus{OrderStatusValidated, OrderStatusPreparation, OrderStatusDelivery, OrderStatusDelivered} {
		if !orderStatusAllowsPayment(status) {
			t.Fatalf("status admissible refusé: %s", status)
		}
	}
	for _, status := range []OrderStatus{OrderStatusPending, OrderStatusCancelled, "UNKNOWN"} {
		if orderStatusAllowsPayment(status) {
			t.Fatalf("status interdit accepté: %s", status)
		}
	}
}
