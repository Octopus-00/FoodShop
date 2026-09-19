package migrations_test

import (
	"context"
	"testing"

	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
)

func TestOrderCustomerTypeMigrationFreshPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 73)).Run(); err != nil {
		t.Fatal(err)
	}
	assertOrderCustomerTypeSchema(t, conn)
	var count int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM schema_migrations WHERE version='073_add_order_customer_type'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("migration 073 count=%d err=%v", count, err)
	}
}

func TestOrderCustomerTypeMigrationUpgradePostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	runCreditMigrationsThrough(t, conn, 72)
	_, _, first, _, second, _ := claimsFixtures(t, conn)
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 73)).Run(); err != nil {
		t.Fatal(err)
	}
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 73)).Run(); err != nil {
		t.Fatalf("second run: %v", err)
	}
	assertOrderCustomerTypeSchema(t, conn)
	var count, oldNull int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*), COUNT(*) FILTER (WHERE customer_type IS NULL) FROM orders WHERE id = ANY($1)`, []int64{first, second}).Scan(&count, &oldNull); err != nil || count != 2 || oldNull != 2 {
		t.Fatalf("legacy orders count=%d null=%d err=%v", count, oldNull, err)
	}
	if _, err := conn.Exec(context.Background(), `UPDATE orders SET customer_type='OTHER' WHERE id=$1`, first); err == nil {
		t.Fatal("PostgreSQL accepted an unknown customer_type")
	}
}

func assertOrderCustomerTypeSchema(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	var dataType, udtName, nullable string
	var defaultValue *string
	if err := conn.QueryRow(context.Background(), `SELECT data_type, udt_name, is_nullable, column_default FROM information_schema.columns WHERE table_schema='public' AND table_name='orders' AND column_name='customer_type'`).Scan(&dataType, &udtName, &nullable, &defaultValue); err != nil {
		t.Fatal(err)
	}
	if dataType != "USER-DEFINED" || udtName != "customer_type" || nullable != "YES" || defaultValue != nil {
		t.Fatalf("customer_type schema: %s %s nullable=%s default=%v", dataType, udtName, nullable, defaultValue)
	}
	var values []string
	rows, err := conn.Query(context.Background(), `SELECT enumlabel FROM pg_enum WHERE enumtypid='customer_type'::regtype ORDER BY enumsortorder`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0] != "INDIVIDUAL" || values[1] != "COMPANY" {
		t.Fatalf("customer_type enum=%v", values)
	}
}
