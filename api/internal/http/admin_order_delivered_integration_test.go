package http_test

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestAdminOrderDeliveredHTTPPostgreSQLEndToEnd traverse la vraie frontière
// HTTP Admin jusqu'à PostgreSQL et vérifie que la confirmation de livraison ne modifie que le
// statut, updated_at et l'événement métier attendu.
func TestAdminOrderDeliveredHTTPPostgreSQLEndToEnd(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	created := fixture.post(t, fixture.individual, fixture.key("admin-delivered-smoke"), fixture.body(nil, fixture.product, "2"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)

	response := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/validate", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("validate=%d %s", response.Code, response.Body.String())
	}
	var updatedAt time.Time
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)
	response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/start-preparation",
		`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusNoContent {
		t.Fatalf("preparation=%d %s", response.Code, response.Body.String())
	}
	fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)
	response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/start-delivery",
		`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusNoContent {
		t.Fatalf("delivery=%d %s", response.Code, response.Body.String())
	}

	var beforeStatus, beforePayment, beforeMode, beforeStock, beforeTotals, beforeItems, beforeInvoice string
	var beforeMovements int
	if err := fixture.pool.QueryRow(t.Context(), `SELECT o.status::text,o.payment_status::text,o.payment_mode::text,s.quantity::text,
		row(o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents,o.delivery_address,o.delivery_postal_code,o.delivery_locality,o.delivery_country,o.planned_delivery_date)::text,
		(SELECT string_agg(row(oi.*)::text,'|' ORDER BY oi.id) FROM order_items oi WHERE oi.order_id=o.id),
		row(i.*)::text,
		(SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id),o.updated_at
		FROM orders o JOIN invoices i ON i.order_id=o.id JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, orderID, fixture.product).
		Scan(&beforeStatus, &beforePayment, &beforeMode, &beforeStock, &beforeTotals, &beforeItems, &beforeInvoice, &beforeMovements, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if beforeStatus != "DELIVERY" {
		t.Fatalf("précondition=%s", beforeStatus)
	}

	response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/mark-delivered",
		`{"expected_updated_at":"`+updatedAt.UTC().Format(time.RFC3339Nano)+`"}`)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("delivered=%d %s", response.Code, response.Body.String())
	}

	var status, payment, mode, stock, totals, items, invoice string
	var movements, events, itemData int
	var afterUpdatedAt time.Time
	if err := fixture.pool.QueryRow(t.Context(), `SELECT o.status::text,o.payment_status::text,o.payment_mode::text,s.quantity::text,
		row(o.total_ht_exact_cents,o.total_ht_cents,o.total_vat_cents,o.total_ttc_cents,o.delivery_address,o.delivery_postal_code,o.delivery_locality,o.delivery_country,o.planned_delivery_date)::text,
		(SELECT string_agg(row(oi.*)::text,'|' ORDER BY oi.id) FROM order_items oi WHERE oi.order_id=o.id),
		row(i.*)::text,
		(SELECT COUNT(*) FROM stock_movements sm JOIN order_items oi ON oi.id=sm.order_item_id WHERE oi.order_id=o.id),
		(SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='DELIVERED' AND oe.created_by_user_id=$3),
		(SELECT COUNT(*) FROM order_events oe WHERE oe.order_id=o.id AND oe.event_type='DELIVERED' AND
			(oe.order_item_id IS NOT NULL OR oe.product_id IS NOT NULL OR oe.product_reference IS NOT NULL OR oe.product_name IS NOT NULL OR oe.quantity_before IS NOT NULL OR oe.quantity_after IS NOT NULL)),o.updated_at
		FROM orders o JOIN invoices i ON i.order_id=o.id JOIN stocks s ON s.product_id=$2 WHERE o.id=$1`, orderID, fixture.product, fixture.admin).
		Scan(&status, &payment, &mode, &stock, &totals, &items, &invoice, &movements, &events, &itemData, &afterUpdatedAt); err != nil {
		t.Fatal(err)
	}
	if status != "DELIVERED" || payment != beforePayment || mode != beforeMode || stock != beforeStock || totals != beforeTotals || items != beforeItems || invoice != beforeInvoice || movements != beforeMovements || events != 1 || itemData != 0 || !afterUpdatedAt.After(updatedAt) {
		t.Fatalf("invariants status=%s payment=%s/%s mode=%s/%s stock=%s/%s movements=%d/%d events=%d item=%d", status, beforePayment, payment, beforeMode, mode, beforeStock, stock, beforeMovements, movements, events, itemData)
	}
}

func TestAdminOrderDeliveredCompanyCanRemainPending(t *testing.T) {
	fixture := newCheckoutE2EFixture(t)
	created := fixture.post(t, fixture.main, fixture.key("company-delivered-pending"), fixture.body(nil, fixture.product, "1.000"))
	orderID, _ := strconv.ParseInt(created.Order.ID, 10, 64)

	response := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/validate", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("validate=%d %s", response.Code, response.Body.String())
	}
	for _, action := range []string{"start-preparation", "start-delivery", "mark-delivered"} {
		var updatedAt time.Time
		fixture.scan(t, `SELECT updated_at FROM orders WHERE id=$1`, &updatedAt, orderID)
		body := `{"expected_updated_at":"` + updatedAt.UTC().Format(time.RFC3339Nano) + `"}`
		if action == "mark-delivered" {
			missing := fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/"+action, body)
			if missing.Code != http.StatusBadRequest {
				t.Fatalf("missing packaging=%d %s", missing.Code, missing.Body.String())
			}
			body = companyPackagingRequest(t, fixture, updatedAt)
		}
		response = fixture.adminMutation(http.MethodPost, "/admin/orders/"+created.Order.ID+"/"+action, body)
		if response.Code != http.StatusNoContent {
			t.Fatalf("%s=%d %s", action, response.Code, response.Body.String())
		}
	}
	var status, paymentStatus, paymentMode string
	if err := fixture.pool.QueryRow(t.Context(), `SELECT status::text,payment_status::text,payment_mode::text FROM orders WHERE id=$1`, orderID).
		Scan(&status, &paymentStatus, &paymentMode); err != nil {
		t.Fatal(err)
	}
	if status != "DELIVERED" || paymentStatus != "PENDING" || paymentMode != "INVOICE" {
		t.Fatalf("company final=%s/%s/%s", status, paymentStatus, paymentMode)
	}
}

func companyPackagingRequest(t *testing.T, fixture *checkoutE2EFixture, updatedAt time.Time) string {
	t.Helper()
	rows, err := fixture.pool.Query(t.Context(), `SELECT id FROM packaging_types WHERE active=TRUE ORDER BY sort_order,id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	items := make([]string, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		items = append(items, fmt.Sprintf(`{"packaging_type_id":"%d","delivered_quantity":0,"returned_quantity":0}`, id))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return `{"expected_updated_at":"` + updatedAt.UTC().Format(time.RFC3339Nano) + `","packaging":[` + strings.Join(items, ",") + `]}`
}
