package migrations_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestOrderCustomerTypeContractFreshPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runner := migrations.NewRunner(conn, "../../migrations")
	if err := runner.Run(); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}
	assertOrderCustomerTypeContract(t, conn)
}

func TestOrderCustomerTypeContractUpgradeAndPreflightPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	ctx := context.Background()
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 73)).Run(); err != nil {
		t.Fatal(err)
	}
	_, userID, first, _, second, _ := claimsFixtures(t, conn)
	if err := migrations.NewRunner(conn, "../../migrations").Run(); err == nil || !strings.Contains(err.Error(), "complete the historical backfill before Contract") {
		t.Fatalf("Contract did not report its explicit NULL preflight: %v", err)
	}
	var nullable string
	var applied, nulls int
	if err := conn.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns WHERE table_name='orders' AND column_name='customer_type'`).Scan(&nullable); err != nil || nullable != "YES" {
		t.Fatalf("failed migration changed nullability: %q %v", nullable, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version='074_set_order_customer_type_not_null'`).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("failed migration recorded: %d %v", applied, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE id=ANY($1) AND customer_type IS NULL`, []int64{first, second}).Scan(&nulls); err != nil || nulls != 2 {
		t.Fatalf("failed migration changed fixtures: %d %v", nulls, err)
	}
	// Both historical fixtures were created for an Individual account.
	if _, err := conn.Exec(ctx, `UPDATE orders SET customer_type='INDIVIDUAL' WHERE id=ANY($1)`, []int64{first, second}); err != nil {
		t.Fatal(err)
	}
	if err := migrations.NewRunner(conn, "../../migrations").Run(); err != nil {
		t.Fatalf("retry after justified fixture correction: %v", err)
	}
	assertOrderCustomerTypeContract(t, conn)
	for _, test := range []struct {
		name, columns, value, code string
	}{
		{"explicit NULL", ",customer_type", ",NULL", "23502"},
		{"omitted column", "", "", "23502"},
		{"unknown enum", ",customer_type", ",'UNKNOWN'", "22P02"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := conn.Exec(ctx, `INSERT INTO orders
				(order_number,customer_user_id,created_by_user_id,status,payment_mode,payment_status,
				 planned_delivery_date,delivery_address,delivery_postal_code,delivery_locality,delivery_country,
				 idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,
				 total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents`+test.columns+`)
				 VALUES('FS-20990101-000001',$1,$1,'DELIVERED','DELIVERY','PENDING',CURRENT_DATE,
				 'Street','1000','City','CH','contract-negative',decode(repeat('00',32),'hex'),
				 1000,1000,0,1000,'CENT','CENT',0`+test.value+`)`, userID)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != test.code {
				t.Fatalf("expected SQLSTATE %s, got %v", test.code, err)
			}
		})
	}
}

func assertOrderCustomerTypeContract(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	var nullable, enumName string
	var defaultValue *string
	var notNull bool
	if err := conn.QueryRow(context.Background(), `SELECT c.is_nullable,c.column_default,c.udt_name,a.attnotnull
		FROM information_schema.columns c JOIN pg_class r ON r.relname=c.table_name
		JOIN pg_namespace n ON n.oid=r.relnamespace AND n.nspname=c.table_schema
		JOIN pg_attribute a ON a.attrelid=r.oid AND a.attname=c.column_name
		WHERE c.table_schema='public' AND c.table_name='orders' AND c.column_name='customer_type'`).
		Scan(&nullable, &defaultValue, &enumName, &notNull); err != nil {
		t.Fatal(err)
	}
	if nullable != "NO" || defaultValue != nil || enumName != "customer_type" || !notNull {
		t.Fatalf("Contract schema: nullable=%s default=%v enum=%s notNull=%t", nullable, defaultValue, enumName, notNull)
	}
	var enumLabels string
	if err := conn.QueryRow(context.Background(), `SELECT string_agg(enumlabel,',' ORDER BY enumsortorder) FROM pg_enum WHERE enumtypid='customer_type'::regtype`).Scan(&enumLabels); err != nil || enumLabels != "INDIVIDUAL,COMPANY" {
		t.Fatalf("Contract enum=%q err=%v", enumLabels, err)
	}
	var applied int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations WHERE version='074_set_order_customer_type_not_null'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("Contract migration count=%d err=%v", applied, err)
	}
}
