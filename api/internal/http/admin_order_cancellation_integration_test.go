package http_test

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Les requêtes concurrentes validation/annulation sont terminées dans les deux ordres possibles
// afin de prouver qu'une seule transition terminale et un seul événement gagnent.
func TestAdminOrderCancellationHTTPPostgreSQLEndToEnd(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	created := fixture.post(t, fixture.individual, fixture.key("admin-cancel-smoke"), fixture.body(nil, fixture.product, "2"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)

	var beforeStatus, beforePayment, beforeMode, beforeStock, beforeOrder, beforeItems string
	var beforeMovements, beforeInvoices, pendingBefore, cancelledBefore int
	var updatedAt time.Time
	if err := fixture.pool.QueryRow(t.Context(), `SELECT o.status::text,o.payment_status::text,o.payment_mode::text,s.quantity::text,
		row(o.customer_user_id,o.company_id,o.created_by_user_id,o.planned_delivery_date,o.customer_number,o.customer_name,o.customer_email,o.customer_phone,o.delivery_address,o.delivery_postal_code,o.delivery_locality,o.delivery_country,o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents)::text,
		(SELECT string_agg(row(oi.*)::text,'|' ORDER BY oi.id) FROM order_items oi WHERE oi.order_id=o.id),
		(SELECT COUNT(*) FROM stock_movements sm WHERE sm.order_item_id IN (SELECT id FROM order_items WHERE order_id=o.id)),
		(SELECT COUNT(*) FROM invoices i WHERE i.order_id=o.id),o.updated_at
		FROM orders o JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, orderID, fixture.product).Scan(
		&beforeStatus, &beforePayment, &beforeMode, &beforeStock, &beforeOrder, &beforeItems,
		&beforeMovements, &beforeInvoices, &updatedAt); err != nil {
		t.Fatal(err)
	}
	fixture.scan(t, `SELECT COUNT(*) FROM orders WHERE status='PENDING'`, &pendingBefore)
	fixture.scan(t, `SELECT COUNT(*) FROM orders WHERE status='CANCELLED'`, &cancelledBefore)
	if beforeStatus != "PENDING" || beforePayment != "PENDING" || beforeMovements != 0 || beforeInvoices != 0 {
		t.Fatalf("préconditions=%s/%s movements=%d invoices=%d", beforeStatus, beforePayment, beforeMovements, beforeInvoices)
	}

	response := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/cancel",
		`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cancel=%d %s", response.Code, response.Body.String())
	}

	var status, payment, mode, stock, orderSnapshot, items string
	var movements, invoices, events, eventItemData, pendingAfter, cancelledAfter int
	var actor int64
	var afterUpdatedAt time.Time
	if err := fixture.pool.QueryRow(t.Context(), `SELECT o.status::text,o.payment_status::text,o.payment_mode::text,s.quantity::text,
		row(o.customer_user_id,o.company_id,o.created_by_user_id,o.planned_delivery_date,o.customer_number,o.customer_name,o.customer_email,o.customer_phone,o.delivery_address,o.delivery_postal_code,o.delivery_locality,o.delivery_country,o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents)::text,
		(SELECT string_agg(row(oi.*)::text,'|' ORDER BY oi.id) FROM order_items oi WHERE oi.order_id=o.id),
		(SELECT COUNT(*) FROM stock_movements sm WHERE sm.order_item_id IN (SELECT id FROM order_items WHERE order_id=o.id)),
		(SELECT COUNT(*) FROM invoices i WHERE i.order_id=o.id),
		(SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='CANCELLED'),
		(SELECT COALESCE(MAX(created_by_user_id),0) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='CANCELLED'),
		(SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='CANCELLED' AND
		 (oe.order_item_id IS NOT NULL OR oe.product_id IS NOT NULL OR oe.product_reference IS NOT NULL OR oe.product_name IS NOT NULL OR oe.quantity_before IS NOT NULL OR oe.quantity_after IS NOT NULL)),o.updated_at
		FROM orders o JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, orderID, fixture.product).Scan(
		&status, &payment, &mode, &stock, &orderSnapshot, &items, &movements, &invoices,
		&events, &actor, &eventItemData, &afterUpdatedAt); err != nil {
		t.Fatal(err)
	}
	fixture.scan(t, `SELECT COUNT(*) FROM orders WHERE status='PENDING'`, &pendingAfter)
	fixture.scan(t, `SELECT COUNT(*) FROM orders WHERE status='CANCELLED'`, &cancelledAfter)
	if status != "CANCELLED" || payment != beforePayment || mode != beforeMode || stock != beforeStock ||
		orderSnapshot != beforeOrder || items != beforeItems || movements != beforeMovements || invoices != beforeInvoices ||
		events != 1 || actor != fixture.admin || eventItemData != 0 || !afterUpdatedAt.After(updatedAt) ||
		pendingAfter != pendingBefore-1 || cancelledAfter != cancelledBefore+1 {
		t.Fatalf("invariants status=%s payment=%s/%s mode=%s/%s stock=%s/%s movements=%d/%d invoices=%d/%d events=%d actor=%d item=%d dashboard=%d/%d %d/%d",
			status, beforePayment, payment, beforeMode, mode, beforeStock, stock, beforeMovements, movements,
			beforeInvoices, invoices, events, actor, eventItemData, pendingBefore, pendingAfter, cancelledBefore, cancelledAfter)
	}

	second := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/cancel",
		`{"expected_updated_at":"`+afterUpdatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if second.Code != http.StatusConflict || !strings.Contains(second.Body.String(), `"code":"already_cancelled"`) {
		t.Fatalf("second=%d %s", second.Code, second.Body.String())
	}
	fixture.scan(t, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='CANCELLED'`, &events, orderID)
	if events != 1 {
		t.Fatalf("events après répétition=%d", events)
	}
}

func TestAdminOrderCancellationConcurrentRequestsCreateOneEvent(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	created := fixture.post(t, fixture.individual, fixture.key("admin-cancel-race"), fixture.body(nil, fixture.product, "1"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)
	var updatedAt time.Time
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)
	body := `{"expected_updated_at":"` + updatedAt.UTC().Format(time.RFC3339Nano) + `"}`
	responses := make([]int, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	for index := range responses {
		go func(index int) {
			defer wait.Done()
			responses[index] = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/cancel", body).Code
		}(index)
	}
	wait.Wait()
	if !((responses[0] == 204 && responses[1] == 409) || (responses[0] == 409 && responses[1] == 204)) {
		t.Fatalf("responses=%v", responses)
	}
	var events int
	fixture.scan(t, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='CANCELLED'`, &events, orderID)
	if events != 1 {
		t.Fatalf("events=%d", events)
	}
}

func TestAdminOrderCancellationRejectsStaleStatesAndPayment(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	for _, test := range []struct {
		name, status, payment, code string
	}{
		{"validated", "VALIDATED", "PENDING", "invalid_state"},
		{"preparation", "PREPARATION", "PENDING", "invalid_state"},
		{"delivery", "DELIVERY", "PENDING", "invalid_state"},
		{"delivered", "DELIVERED", "PENDING", "invalid_state"},
		{"paid", "PENDING", "PAID", "payment_incompatible"},
	} {
		t.Run(test.name, func(t *testing.T) {
			created := fixture.post(t, fixture.individual, fixture.key("cancel-state-"+test.name), fixture.body(nil, fixture.product, "1"))
			orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)
			fixture.exec(t, `UPDATE orders SET status=$2,payment_status=$3,updated_at=updated_at+interval '1 second' WHERE id=$1`, orderID, test.status, test.payment)
			var updatedAt time.Time
			fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)
			response := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/cancel",
				`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
			if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) {
				t.Fatalf("response=%d %s", response.Code, response.Body.String())
			}
			var events int
			fixture.scan(t, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='CANCELLED'`, &events, orderID)
			if events != 0 {
				t.Fatalf("events=%d", events)
			}
		})
	}

	created := fixture.post(t, fixture.individual, fixture.key("cancel-stale"), fixture.body(nil, fixture.product, "1"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)
	var updatedAt time.Time
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)
	stale := updatedAt.Add(-time.Second)
	response := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/cancel",
		`{"expected_updated_at":"`+stale.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"stale_order"`) {
		t.Fatalf("stale=%d %s", response.Code, response.Body.String())
	}
	var status string
	var events int
	if err := fixture.pool.QueryRow(t.Context(), `SELECT status::text,(SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='CANCELLED') FROM orders WHERE id=$1`, orderID).Scan(&status, &events); err != nil {
		t.Fatal(err)
	}
	if status != "PENDING" || events != 0 {
		t.Fatalf("stale changed status/events=%s/%d", status, events)
	}
}

func TestAdminOrderCancellationAndValidationSerializeBothWays(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)

	cancelFirst := fixture.post(t, fixture.individual, fixture.key("cancel-before-validation"), fixture.body(nil, fixture.product, "1"))
	cancelFirstID, _ := strconv.ParseInt(cancelFirst.Order.ID, 10, 64)
	var updatedAt time.Time
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, cancelFirstID)
	response := fixture.adminMutation(http.MethodPost, "/admin/orders/"+cancelFirst.Order.ID+"/cancel",
		`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusNoContent {
		t.Fatalf("cancel first=%d %s", response.Code, response.Body.String())
	}
	response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+cancelFirst.Order.ID+"/validate", "")
	if response.Code != http.StatusConflict {
		t.Fatalf("validate after cancel=%d %s", response.Code, response.Body.String())
	}
	var status string
	var sales, invoices, validatedEvents int
	if err := fixture.pool.QueryRow(t.Context(), `SELECT status::text,
		(SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)),
		(SELECT COUNT(*) FROM invoices WHERE order_id=$1),
		(SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='VALIDATED')
		FROM orders WHERE id=$1`, cancelFirstID).Scan(&status, &sales, &invoices, &validatedEvents); err != nil {
		t.Fatal(err)
	}
	if status != "CANCELLED" || sales != 0 || invoices != 0 || validatedEvents != 0 {
		t.Fatalf("partial validation=%s sales=%d invoices=%d events=%d", status, sales, invoices, validatedEvents)
	}

	validateFirst := fixture.post(t, fixture.individual, fixture.key("validation-before-cancel"), fixture.body(nil, fixture.product, "1"))
	validateFirstID, _ := strconv.ParseInt(validateFirst.Order.ID, 10, 64)
	response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+validateFirst.Order.ID+"/validate", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("validate first=%d %s", response.Code, response.Body.String())
	}
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, validateFirstID)
	response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+validateFirst.Order.ID+"/cancel",
		`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"invalid_state"`) {
		t.Fatalf("cancel after validate=%d %s", response.Code, response.Body.String())
	}
	if err := fixture.pool.QueryRow(t.Context(), `SELECT status::text,
		(SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)),
		(SELECT COUNT(*) FROM invoices WHERE order_id=$1)
		FROM orders WHERE id=$1`, validateFirstID).Scan(&status, &sales, &invoices); err != nil {
		t.Fatal(err)
	}
	if status != "VALIDATED" || sales != 1 || invoices != 1 {
		t.Fatalf("validation result=%s sales=%d invoices=%d", status, sales, invoices)
	}
}

func TestAdminOrderCancellationAndValidationConcurrent(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	created := fixture.post(t, fixture.individual, fixture.key("cancel-validation-race"), fixture.body(nil, fixture.product, "1"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)
	var updatedAt time.Time
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)

	responses := make([]int, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		responses[0] = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/cancel",
			`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`).Code
	}()
	go func() {
		defer wait.Done()
		responses[1] = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/validate", "").Code
	}()
	wait.Wait()
	if !((responses[0] == http.StatusNoContent && responses[1] == http.StatusConflict) ||
		(responses[0] == http.StatusConflict && responses[1] == http.StatusNoContent)) {
		t.Fatalf("responses cancel/validate=%v", responses)
	}

	var status string
	var cancellations, validations, sales, invoices int
	if err := fixture.pool.QueryRow(t.Context(), `SELECT status::text,
		(SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='CANCELLED'),
		(SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='VALIDATED'),
		(SELECT COUNT(*) FROM stock_movements WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id=$1)),
		(SELECT COUNT(*) FROM invoices WHERE order_id=$1)
		FROM orders WHERE id=$1`, orderID).Scan(&status, &cancellations, &validations, &sales, &invoices); err != nil {
		t.Fatal(err)
	}
	if status == "CANCELLED" {
		if cancellations != 1 || validations != 0 || sales != 0 || invoices != 0 {
			t.Fatalf("cancel winner status=%s cancelled=%d validated=%d sales=%d invoices=%d", status, cancellations, validations, sales, invoices)
		}
		return
	}
	if status != "VALIDATED" || cancellations != 0 || validations != 1 || sales != 1 || invoices != 1 {
		t.Fatalf("validation winner status=%s cancelled=%d validated=%d sales=%d invoices=%d", status, cancellations, validations, sales, invoices)
	}
}
