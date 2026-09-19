package orders

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

// The fixture creates a separate PostgreSQL database migrated through 074.
func TestAdminOrdersFiltersPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t, 74)
	ctx := context.Background()
	var terminal string
	if err := fixture.pool.QueryRow(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&terminal); err != nil || terminal != "074_set_order_customer_type_not_null" {
		t.Fatalf("migration=%s err=%v", terminal, err)
	}
	individual := fixture.createUser(t, "individual", "INDIVIDUAL", "USER")
	companyUser := fixture.createUser(t, "company", "COMPANY", "USER")
	companyID := fixture.createCompany(t, companyUser, "filtered-orders")
	create := func(customerID int64, company *int64, instant string, status OrderStatus, name string) int64 {
		t.Helper()
		id, _ := fixture.createInvoice(t, customerID, company, customerID, "100")
		if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET created_at=$2,status=$3::order_status,customer_name=$4 WHERE id=$1`,
			id, instant, string(status), name); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := create(companyUser, &companyID, "2026-03-28T22:59:59Z", OrderStatusPending, "Other before")
	start := create(companyUser, &companyID, "2026-03-28T23:00:00Z", OrderStatusPending, "Target start")
	middle := create(companyUser, &companyID, "2026-03-29T10:00:00Z", OrderStatusPending, "Target middle")
	tie := create(companyUser, &companyID, "2026-03-29T10:00:00Z", OrderStatusPending, "Target tie")
	last := create(companyUser, &companyID, "2026-03-29T21:59:59Z", OrderStatusPending, "Target last")
	ind := create(individual, nil, "2026-03-29T12:00:00Z", OrderStatusPending, "Target individual")
	delivered := create(companyUser, &companyID, "2026-03-29T13:00:00Z", OrderStatusDelivered, "Target delivered")
	end := create(companyUser, &companyID, "2026-03-29T22:00:00Z", OrderStatusPending, "Other end")
	after := create(companyUser, &companyID, "2026-03-29T22:00:01Z", OrderStatusPending, "Other after")
	_ = after
	company := OrderCustomerTypeCompany
	individualType := OrderCustomerTypeIndividual
	pending := OrderStatusPending
	repository := NewAdminOrderRepository(fixture.pool)
	for _, test := range []struct {
		name   string
		filter AdminOrderFilter
		want   []int64
	}{
		{"type only", AdminOrderFilter{CustomerType: &company}, []int64{before, start, middle, tie, last, delivered, end, after}},
		{"individual type", AdminOrderFilter{CustomerType: &individualType}, []int64{ind}},
		{"from only", AdminOrderFilter{CreatedFrom: "2026-03-29"}, []int64{start, middle, tie, last, ind, delivered, end, after}},
		{"to only", AdminOrderFilter{CreatedTo: "2026-03-29"}, []int64{before, start, middle, tie, last, ind, delivered}},
		{"same day", AdminOrderFilter{CreatedFrom: "2026-03-29", CreatedTo: "2026-03-29"}, []int64{start, middle, tie, last, ind, delivered}},
		{"range", AdminOrderFilter{CreatedFrom: "2026-03-28", CreatedTo: "2026-03-29"}, []int64{before, start, middle, tie, last, ind, delivered}},
		{"type and status", AdminOrderFilter{CustomerType: &company, Status: &pending}, []int64{before, start, middle, tie, last, end, after}},
		{"type and q", AdminOrderFilter{CustomerType: &company, Query: "Target"}, []int64{start, middle, tie, last, delivered}},
		{"type and dates", AdminOrderFilter{CustomerType: &company, CreatedFrom: "2026-03-29", CreatedTo: "2026-03-29"}, []int64{start, middle, tie, last, delivered}},
		{"all filters", AdminOrderFilter{Status: &pending, Query: "Target", CustomerType: &company, CreatedFrom: "2026-03-29", CreatedTo: "2026-03-29"}, []int64{start, middle, tie, last}},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.filter.Page, test.filter.Limit = 1, 40
			page, err := repository.ListAdminOrders(ctx, test.filter)
			if err != nil || page.Total != int64(len(test.want)) || !sameOrderIDs(page.Items, test.want) {
				t.Fatalf("total=%d items=%v want=%v err=%v", page.Total, summaryIDs(page.Items), test.want, err)
			}
		})
	}

	filter := AdminOrderCursorFilter{Limit: 2, Status: &pending, Query: "Target", CustomerType: &company,
		CreatedFrom: "2026-03-29", CreatedTo: "2026-03-29", Direction: AdminOrderCursorNext}
	first, err := repository.ListAdminOrdersCursor(ctx, filter)
	if err != nil || !reflect.DeepEqual(summaryIDs(first.Items), []int64{last, tie}) || !first.HasNext || first.HasPrevious {
		t.Fatalf("first=%v err=%v", summaryIDs(first.Items), err)
	}
	filter.Anchor = &AdminOrderCursorPosition{CreatedAt: first.Items[1].CreatedAt, ID: first.Items[1].ID}
	second, err := repository.ListAdminOrdersCursor(ctx, filter)
	if err != nil || !reflect.DeepEqual(summaryIDs(second.Items), []int64{middle, start}) || second.HasNext || !second.HasPrevious {
		t.Fatalf("second=%v err=%v", summaryIDs(second.Items), err)
	}
	filter.Direction = AdminOrderCursorPrevious
	filter.Anchor = &AdminOrderCursorPosition{CreatedAt: second.Items[0].CreatedAt, ID: second.Items[0].ID}
	back, err := repository.ListAdminOrdersCursor(ctx, filter)
	if err != nil || !reflect.DeepEqual(summaryIDs(back.Items), []int64{last, tie}) || back.HasPrevious || !back.HasNext {
		t.Fatalf("back=%v err=%v", summaryIDs(back.Items), err)
	}
	newest := create(companyUser, &companyID, "2026-03-29T21:59:59.500Z", OrderStatusPending, "Target inserted")
	filter.Direction = AdminOrderCursorNext
	filter.Anchor = &AdminOrderCursorPosition{CreatedAt: first.Items[1].CreatedAt, ID: first.Items[1].ID}
	afterInsert, err := repository.ListAdminOrdersCursor(ctx, filter)
	if err != nil || !reflect.DeepEqual(summaryIDs(afterInsert.Items), []int64{middle, start}) || newest == 0 {
		t.Fatalf("after insert=%v err=%v", summaryIDs(afterInsert.Items), err)
	}
}

func TestAdminOrdersAutumnDSTPostgreSQL(t *testing.T) {
	fixture := newCreditSettlementIntegrationFixture(t, 74)
	ctx := context.Background()
	owner := fixture.createUser(t, "autumn", "INDIVIDUAL", "USER")
	create := func(instant string) int64 {
		t.Helper()
		id, _ := fixture.createInvoice(t, owner, nil, owner, "100")
		if _, err := fixture.pool.Exec(ctx, `UPDATE orders SET created_at=$2 WHERE id=$1`, id, instant); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := create("2026-10-24T21:59:59Z")
	start := create("2026-10-24T22:00:00Z")
	middle := create("2026-10-25T12:00:00Z")
	end := create("2026-10-25T23:00:00Z")
	after := create("2026-10-25T23:00:01Z")
	repository := NewAdminOrderRepository(fixture.pool)
	for _, test := range []struct {
		from, to string
		want     []int64
	}{
		{"2026-10-25", "2026-10-25", []int64{start, middle}},
		{"2026-10-25", "", []int64{start, middle, end, after}},
		{"", "2026-10-25", []int64{before, start, middle}},
	} {
		page, err := repository.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40, CreatedFrom: test.from, CreatedTo: test.to})
		if err != nil || page.Total != int64(len(test.want)) || !sameOrderIDs(page.Items, test.want) {
			t.Fatalf("%s/%s total=%d ids=%v want=%v err=%v", test.from, test.to, page.Total, summaryIDs(page.Items), test.want, err)
		}
	}
	cursorFilter := AdminOrderCursorFilter{Limit: 1, CreatedFrom: "2026-10-25", CreatedTo: "2026-10-25", Direction: AdminOrderCursorNext}
	first, err := repository.ListAdminOrdersCursor(ctx, cursorFilter)
	if err != nil || !reflect.DeepEqual(summaryIDs(first.Items), []int64{middle}) || !first.HasNext {
		t.Fatalf("autumn first=%v err=%v", summaryIDs(first.Items), err)
	}
	cursorFilter.Anchor = &AdminOrderCursorPosition{CreatedAt: first.Items[0].CreatedAt, ID: first.Items[0].ID}
	second, err := repository.ListAdminOrdersCursor(ctx, cursorFilter)
	if err != nil || !reflect.DeepEqual(summaryIDs(second.Items), []int64{start}) || second.HasNext || !second.HasPrevious {
		t.Fatalf("autumn second=%v err=%v", summaryIDs(second.Items), err)
	}
}

func summaryIDs(items []AdminOrderSummary) []int64 {
	ids := make([]int64, len(items))
	for index, item := range items {
		ids[index] = item.ID
	}
	return ids
}

func sameOrderIDs(items []AdminOrderSummary, expected []int64) bool {
	actual := summaryIDs(items)
	if len(actual) != len(expected) {
		return false
	}
	sort.Slice(actual, func(i, j int) bool { return actual[i] < actual[j] })
	want := append([]int64(nil), expected...)
	sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
	for i := range want {
		if actual[i] != want[i] {
			return false
		}
	}
	return true
}
