package orders

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const adminOrdersChronologicalIndex = "idx_orders_created_at_id"
const adminOrdersIndexMigration = "075_add_orders_created_at_id_index"

func TestAdminOrdersChronologicalIndexFreshPostgreSQL(t *testing.T) {
	fixture := testdb.Create(t, "orderindex", "../../migrations")
	assertAdminOrdersIndex(t, fixture.Pool)
	conn := connectAdminOrdersIndexMigration(t, fixture.Name)
	if err := migrations.NewRunner(conn, "../../migrations").Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}
	assertAdminOrdersIndex(t, fixture.Pool)
}

func TestAdminOrdersChronologicalIndexUpgradePostgreSQL(t *testing.T) {
	ctx := context.Background()
	fixture := testdb.Create(t, "orderindex", orderMigrationsThrough(t, 74))
	conn := connectAdminOrdersIndexMigration(t, fixture.Name)
	var missing int
	if err := fixture.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes
		WHERE schemaname='public' AND tablename='orders' AND indexname=$1`, adminOrdersChronologicalIndex).Scan(&missing); err != nil || missing != 0 {
		t.Fatalf("index already exists before 075: %d %v", missing, err)
	}
	seedAdminOrdersIndexFixture(t, fixture.Pool)

	// A conflicting name is a hard migration error, not a silent IF NOT EXISTS.
	if _, err := fixture.Pool.Exec(ctx, `CREATE INDEX idx_orders_created_at_id ON orders(id)`); err != nil {
		t.Fatal(err)
	}
	runner := migrations.NewRunner(conn, "../../migrations")
	if err := runner.Run(); err == nil {
		t.Fatal("075 unexpectedly accepted an index-name collision")
	}
	var applied int
	if err := fixture.Pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations WHERE version=$1`, adminOrdersIndexMigration).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("failed migration recorded: %d %v", applied, err)
	}
	if _, err := fixture.Pool.Exec(ctx, `DROP INDEX idx_orders_created_at_id`); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("upgrade 074 to 075: %v", err)
	}
	assertAdminOrdersIndex(t, fixture.Pool)
	assertAdminOrdersIndexPlans(t, fixture.Pool)
	assertAdminOrdersIndexRegressions(t, fixture.Pool)
}

func connectAdminOrdersIndexMigration(t *testing.T, name string) *pgx.Conn {
	t.Helper()
	if err := testdb.CheckTarget(name, name); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	cfg.DBName = name
	conn, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	var actual string
	if err := conn.QueryRow(context.Background(), `SELECT current_database()`).Scan(&actual); err != nil {
		t.Fatal(err)
	}
	if err := testdb.CheckTarget(actual, name); err != nil {
		t.Fatal(err)
	}
	return conn
}

func assertAdminOrdersIndex(t *testing.T, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) {
	t.Helper()
	var definition, method string
	var valid, ready, unique bool
	var keyCount, columnCount int
	var predicate *string
	err := db.QueryRow(context.Background(), `SELECT pg_get_indexdef(i.indexrelid),am.amname,
		i.indisvalid,i.indisready,i.indisunique,i.indnkeyatts,i.indnatts,
		pg_get_expr(i.indpred,i.indrelid)
		FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid
		JOIN pg_am am ON am.oid=c.relam
		WHERE c.relname=$1 AND i.indrelid='orders'::regclass`, adminOrdersChronologicalIndex).
		Scan(&definition, &method, &valid, &ready, &unique, &keyCount, &columnCount, &predicate)
	if err != nil {
		t.Fatal(err)
	}
	want := "CREATE INDEX idx_orders_created_at_id ON public.orders USING btree (created_at DESC, id DESC)"
	if definition != want || method != "btree" || !valid || !ready || unique || keyCount != 2 || columnCount != 2 || predicate != nil {
		t.Fatalf("unexpected index: %q method=%s valid=%t ready=%t unique=%t keys=%d cols=%d predicate=%v",
			definition, method, valid, ready, unique, keyCount, columnCount, predicate)
	}
	var applied, pending int
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM schema_migrations WHERE version=$1`, adminOrdersIndexMigration).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("075 applied=%d err=%v", applied, err)
	}
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM pg_indexes WHERE schemaname='public' AND indexname='idx_orders_pending_created'`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("Pending index retained=%d err=%v", pending, err)
	}
}

func seedAdminOrdersIndexFixture(t *testing.T, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}) {
	t.Helper()
	ctx := context.Background()
	var userID int64
	if err := db.QueryRow(ctx, `INSERT INTO users(email,first_name,last_name,customer_type,role,active)
		VALUES('fictional-index@example.invalid','Fictional','Index','INDIVIDUAL','USER',true) RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	_, err := db.Exec(ctx, `INSERT INTO orders(order_number,customer_user_id,created_by_user_id,status,payment_mode,
		payment_status,planned_delivery_date,customer_name,delivery_address,delivery_postal_code,
		delivery_locality,delivery_country,created_at,updated_at,idempotency_key,idempotency_request_hash,
		total_ht_exact_cents,total_ht_cents,total_vat_cents,total_ttc_cents,total_ht_rounding_policy,
		total_ttc_rounding_policy,cash_rounding_cents,customer_type)
	SELECT 'FS-20260919-'||lpad(g::text,6,'0'),$1,$1,
		CASE WHEN g%5=0 THEN 'PENDING' ELSE 'DELIVERED' END::order_status,
		'INVOICE'::payment_mode,'PENDING'::payment_status,date '2026-09-20',
		'Fictional Index '||g,'Bench 1','8000','Zurich','CH',
		(date '2026-09-19'-(g%365))::timestamp AT TIME ZONE 'Europe/Zurich'
			+ make_interval(mins=>g%100),
		(date '2026-09-19'-(g%365))::timestamp AT TIME ZONE 'Europe/Zurich'
			+ make_interval(mins=>g%100),
		'index-'||g,decode(repeat('ab',32),'hex'),1000,1000,0,1000,'CENT','CENT',0,
		'INDIVIDUAL'::customer_type
	FROM generate_series(1,20000) g`, userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `ANALYZE orders`); err != nil {
		t.Fatal(err)
	}
}

func assertAdminOrdersIndexPlans(t *testing.T, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) {
	t.Helper()
	for _, test := range []struct{ name, sql, index string }{
		{"first page", `SELECT id,order_number,customer_name,created_at FROM orders ORDER BY created_at DESC,id DESC LIMIT 41`, adminOrdersChronologicalIndex},
		{"cursor", `SELECT id,order_number,customer_name,created_at FROM orders
			WHERE (created_at,id)<('2026-09-01'::timestamptz,10000)
			ORDER BY created_at DESC,id DESC LIMIT 41`, adminOrdersChronologicalIndex},
		{"date", `SELECT id,order_number,customer_name,created_at FROM orders
			WHERE created_at >= '2026-08-01'::timestamptz AND created_at < '2026-09-20'::timestamptz
			ORDER BY created_at DESC,id DESC LIMIT 41`, adminOrdersChronologicalIndex},
		{"Pending", `SELECT id,order_number,customer_name,created_at FROM orders
			WHERE status='PENDING' ORDER BY created_at DESC,id DESC LIMIT 41`, "idx_orders_pending_created"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var raw []byte
			if err := db.QueryRow(context.Background(), `EXPLAIN (FORMAT JSON) `+test.sql).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"Index Name": "`+test.index+`"`) {
				t.Fatalf("planner did not use %s: %s", test.index, raw)
			}
			var plan []json.RawMessage
			if err := json.Unmarshal(raw, &plan); err != nil || len(plan) != 1 {
				t.Fatalf("invalid EXPLAIN JSON: %v", err)
			}
		})
	}
}

func assertAdminOrdersIndexRegressions(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	repo := NewAdminOrderRepository(pool)
	kind := OrderCustomerTypeIndividual
	pending := OrderStatusPending
	legacy, err := repo.ListAdminOrders(ctx, AdminOrderFilter{Page: 1, Limit: 40,
		CustomerType: &kind, Status: &pending, Query: "FS-2026",
		CreatedFrom: "2026-08-01", CreatedTo: "2026-09-19"})
	if err != nil || legacy.Total == 0 || len(legacy.Items) == 0 {
		t.Fatalf("legacy filters after 075: total=%d items=%d err=%v", legacy.Total, len(legacy.Items), err)
	}
	cursor, err := repo.ListAdminOrdersCursor(ctx, AdminOrderCursorFilter{Limit: 40,
		CustomerType: &kind, Status: &pending, Query: "FS-2026",
		CreatedFrom: "2026-08-01", CreatedTo: "2026-09-19", Direction: AdminOrderCursorNext})
	if err != nil || len(cursor.Items) == 0 || cursor.Items[0].ID != legacy.Items[0].ID {
		t.Fatalf("cursor filters after 075: items=%d err=%v", len(cursor.Items), err)
	}
	var size int64
	if err := pool.QueryRow(ctx, `SELECT pg_relation_size($1::regclass)`, adminOrdersChronologicalIndex).Scan(&size); err != nil || size <= 0 {
		t.Fatalf("index size=%d err=%v", size, err)
	}
	t.Logf("075 index size for 20k orders: %d bytes", size)
}
