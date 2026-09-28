package migrations_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

// La migration est exécutée sur PostgreSQL réel pour vérifier à la fois le schéma frais et le refus
// atomique des anciens Claims/Refunds incompatibles.
func TestClaimsFoundationMigrationPostgreSQL(t *testing.T) {
	conn, schema := claimsMigrationDatabase(t)
	ctx := context.Background()
	runner := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 66))
	if err := runner.Run(); err != nil {
		t.Fatalf("migrate fresh database through 066: %v", err)
	}
	if err := runner.Run(); err != nil {
		t.Fatalf("second migration run: %v", err)
	}

	var applied int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version='066_harden_claims_foundation'`).Scan(&applied); err != nil || applied != 1 {
		t.Fatalf("migration 066 application count=%d err=%v", applied, err)
	}

	adminID, userID, orderA, itemA, orderB, itemB := claimsFixtures(t, conn)
	assertRejected := func(name, statement string, arguments ...any) {
		t.Helper()
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatalf("%s begin: %v", name, err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, statement, arguments...); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}

	insertClaim := `INSERT INTO claims
        (order_id,order_item_id,reason,description,status,claimed_quantity,
         created_by_admin_user_id,resolved_at,resolved_by_admin_user_id,decision_comment)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`
	assertRejected("OrderItem from another Order", insertClaim,
		orderA, itemB, "QUALITY_PROBLEM", nil, "OPEN", "1.000", adminID, nil, nil, nil)
	assertRejected("zero quantity", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "OPEN", "0.000", adminID, nil, nil, nil)
	assertRejected("negative quantity", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "OPEN", "-1.000", adminID, nil, nil, nil)
	assertRejected("OTHER null description", insertClaim,
		orderA, itemA, "OTHER", nil, "OPEN", "1.000", adminID, nil, nil, nil)
	assertRejected("OTHER empty description", insertClaim,
		orderA, itemA, "OTHER", "", "OPEN", "1.000", adminID, nil, nil, nil)
	assertRejected("OTHER whitespace description", insertClaim,
		orderA, itemA, "OTHER", "   ", "OPEN", "1.000", adminID, nil, nil, nil)
	assertRejected("description over 1000 characters", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", strings.Repeat("x", 1001), "OPEN", "1.000", adminID, nil, nil, nil)
	assertRejected("decision comment over 1000 characters", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "ACCEPTED", "1.000", adminID, time.Now(), adminID, strings.Repeat("x", 1001))
	assertRejected("OPEN with resolution", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "OPEN", "1.000", adminID, time.Now(), adminID, nil)
	assertRejected("OPEN with decision comment", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "OPEN", "1.000", adminID, nil, nil, "comment")
	assertRejected("terminal without resolution", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "ACCEPTED", "1.000", adminID, nil, nil, nil)
	assertRejected("unknown creator", insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "OPEN", "1.000", adminID+999999, nil, nil, nil)

	var otherClaimID, creditClaimID, replacementClaimID int64
	if err := conn.QueryRow(ctx, insertClaim,
		orderA, itemA, "OTHER", "Valid details", "OPEN", "1.000", adminID, nil, nil, nil).Scan(&otherClaimID); err != nil {
		t.Fatalf("valid OTHER Claim: %v", err)
	}
	if err := conn.QueryRow(ctx, insertClaim,
		orderA, itemA, "QUALITY_PROBLEM", nil, "ACCEPTED", "1.000", adminID, time.Now(), adminID, nil).Scan(&creditClaimID); err != nil {
		t.Fatalf("valid nullable description Claim: %v", err)
	}
	if err := conn.QueryRow(ctx, insertClaim,
		orderB, itemB, "DAMAGED_PRODUCT", nil, "ACCEPTED", "1.000", adminID, time.Now(), adminID, "accepted").Scan(&replacementClaimID); err != nil {
		t.Fatalf("valid terminal Claim: %v", err)
	}

	assertRejected("Claim event missing Claim", `INSERT INTO claim_events(claim_id,event_type,created_by_admin_user_id) VALUES($1,'CREATED',$2)`, otherClaimID+999999, adminID)
	assertRejected("Claim event missing user", `INSERT INTO claim_events(claim_id,event_type,created_by_admin_user_id) VALUES($1,'CREATED',$2)`, otherClaimID, userID+999999)
	assertRejected("invalid Claim event type", `INSERT INTO claim_events(claim_id,event_type,created_by_admin_user_id) VALUES($1,'UPDATED',$2)`, otherClaimID, adminID)
	if _, err := conn.Exec(ctx, `INSERT INTO claim_events(claim_id,event_type,created_by_admin_user_id) VALUES($1,'CREATED',$2)`, otherClaimID, adminID); err != nil {
		t.Fatalf("valid Claim event: %v", err)
	}

	if _, err := conn.Exec(ctx, `INSERT INTO claim_outcomes(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'CREDIT_NOTE',$2)`, creditClaimID, adminID); err != nil {
		t.Fatalf("CREDIT_NOTE outcome: %v", err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO claim_outcomes(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'REPLACEMENT',$2)`, replacementClaimID, adminID); err != nil {
		t.Fatalf("REPLACEMENT outcome: %v", err)
	}
	assertRejected("REFUND outcome", `INSERT INTO claim_outcomes(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'REFUND',$2)`, otherClaimID, adminID)
	assertRejected("arbitrary outcome", `INSERT INTO claim_outcomes(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'DISCOUNT',$2)`, otherClaimID, adminID)
	assertRejected("second outcome", `INSERT INTO claim_outcomes(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'REPLACEMENT',$2)`, creditClaimID, adminID)

	assertClaimsSchema(t, conn, schema)
}

func TestClaimsFoundationPreflightRejectsHistoricalClaimPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	migrateClaimsThrough065(t, conn)
	_, userID, orderID, itemID, _, _ := claimsFixtures(t, conn)
	if _, err := conn.Exec(context.Background(), `INSERT INTO claims
        (order_id,order_item_id,customer_user_id,reason,status,claimed_quantity)
        VALUES($1,$2,$3,'QUALITY_PROBLEM','OPEN',1.000)`, orderID, itemID, userID); err != nil {
		t.Fatalf("insert historical Claim: %v", err)
	}

	err := migrations.NewRunner(conn, "../../migrations").Run()
	if err == nil || !strings.Contains(err.Error(), "Claim author cannot be reconstructed") {
		t.Fatalf("historical Claim preflight error=%v", err)
	}
	assertMigration066RolledBack(t, conn)
}

func TestClaimsFoundationPreflightRejectsHistoricalRefundPostgreSQL(t *testing.T) {
	conn, _ := claimsMigrationDatabase(t)
	migrateClaimsThrough065(t, conn)
	adminID, userID, orderID, itemID, _, _ := claimsFixtures(t, conn)
	var claimID int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO claims
        (order_id,order_item_id,customer_user_id,reason,status,claimed_quantity)
        VALUES($1,$2,$3,'QUALITY_PROBLEM','OPEN',1.000) RETURNING id`, orderID, itemID, userID).Scan(&claimID); err != nil {
		t.Fatalf("insert historical Claim: %v", err)
	}
	if _, err := conn.Exec(context.Background(), `INSERT INTO claim_outcomes(claim_id,outcome_type,created_by_user_id) VALUES($1,'REFUND',$2)`, claimID, adminID); err != nil {
		t.Fatalf("insert historical REFUND outcome: %v", err)
	}
	if _, err := conn.Exec(context.Background(), `INSERT INTO refunds(claim_id,order_id,amount_cents,created_by_user_id) VALUES($1,$2,100,$3)`, claimID, orderID, adminID); err != nil {
		t.Fatalf("insert historical refund: %v", err)
	}

	err := migrations.NewRunner(conn, "../../migrations").Run()
	if err == nil || !strings.Contains(err.Error(), "REFUND Claim outcome exists") || !strings.Contains(err.Error(), "refund row exists") {
		t.Fatalf("historical REFUND preflight error=%v", err)
	}
	assertMigration066RolledBack(t, conn)
}

func claimsMigrationDatabase(t *testing.T) (*pgx.Conn, string) {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("load PostgreSQL configuration")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("database forbidden: %q", cfg.DBName)
	}
	adminConn, err := database.Connect(cfg)
	if err != nil {
		t.Fatal("connect PostgreSQL")
	}
	databaseName := fmt.Sprintf("foodshop_claims_migration_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{databaseName}.Sanitize()
	if _, err = adminConn.Exec(context.Background(), "CREATE DATABASE "+identifier+" TEMPLATE template0"); err != nil {
		adminConn.Close(context.Background())
		t.Fatalf("create isolated database: %v", err)
	}
	cfg.DBName = databaseName
	conn, err := database.Connect(cfg)
	if err != nil {
		_, _ = adminConn.Exec(context.Background(), "DROP DATABASE "+identifier+" WITH (FORCE)")
		adminConn.Close(context.Background())
		t.Fatalf("connect isolated database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = conn.Close(ctx)
		_, _ = adminConn.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(ctx)
	})
	return conn, "public"
}

func migrateClaimsThrough065(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	if err := migrations.NewRunner(conn, claimsMigrationDirectoryThrough(t, 65)).Run(); err != nil {
		t.Fatalf("migrate through 065: %v", err)
	}
}

func claimsMigrationDirectoryThrough(t *testing.T, maximum int) string {
	t.Helper()
	directory := t.TempDir()
	entries, err := os.ReadDir("../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		prefix := strings.SplitN(entry.Name(), "_", 2)[0]
		version, parseErr := strconv.Atoi(prefix)
		if parseErr != nil || version > maximum {
			continue
		}
		contents, readErr := os.ReadFile(filepath.Join("../../migrations", entry.Name()))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if writeErr := os.WriteFile(filepath.Join(directory, entry.Name()), contents, 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	return directory
}

func claimsFixtures(t *testing.T, conn *pgx.Conn) (adminID, userID, orderA, itemA, orderB, itemB int64) {
	t.Helper()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	if err := conn.QueryRow(ctx, `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role)
        VALUES($1,'hash','Admin','Claims','INDIVIDUAL','ADMIN') RETURNING id`, fmt.Sprintf("claims-admin-%d@example.invalid", stamp)).Scan(&adminID); err != nil {
		t.Fatalf("create Admin fixture: %v", err)
	}
	if err := conn.QueryRow(ctx, `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role)
        VALUES($1,'hash','Client','Claims','INDIVIDUAL','USER') RETURNING id`, fmt.Sprintf("claims-user-%d@example.invalid", stamp)).Scan(&userID); err != nil {
		t.Fatalf("create User fixture: %v", err)
	}
	createOrder := func(suffix string) (int64, int64) {
		t.Helper()
		var orderID, itemID int64
		if err := conn.QueryRow(ctx, `INSERT INTO orders
            (order_number,customer_user_id,created_by_user_id,status,payment_mode,payment_status,
             planned_delivery_date,delivery_address,delivery_postal_code,delivery_locality,delivery_country,
             idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,
             total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents)
            VALUES($1,$2,$2,'DELIVERED','INVOICE','PENDING',CURRENT_DATE,'Street','1000','City','CH',
                   $3,$4,1000.000,1000,0,1000,'CENT','CENT',0) RETURNING id`,
			fmt.Sprintf("FS-20260915-%06d", (stamp+int64(suffix[0]))%1000000), userID,
			fmt.Sprintf("claims-%d-%s", stamp, suffix), make([]byte, 32)).Scan(&orderID); err != nil {
			t.Fatalf("create Order fixture: %v", err)
		}
		if err := conn.QueryRow(ctx, `INSERT INTO order_items
            (order_id,product_reference,product_name,quantity,unit_price_cents,line_total_cents,
             product_unit,vat_rate,line_ht_exact_cents)
            VALUES($1,$2,'Claims product',10.000,100,1000,'KG',0,1000.000) RETURNING id`,
			orderID, fmt.Sprintf("CLAIM-%d-%s", stamp, suffix)).Scan(&itemID); err != nil {
			t.Fatalf("create OrderItem fixture: %v", err)
		}
		return orderID, itemID
	}
	orderA, itemA = createOrder("A")
	orderB, itemB = createOrder("B")
	return
}

func assertClaimsSchema(t *testing.T, conn *pgx.Conn, schema string) {
	t.Helper()
	ctx := context.Background()
	var refundsName *string
	if err := conn.QueryRow(ctx, `SELECT to_regclass($1)::text`, schema+".refunds").Scan(&refundsName); err != nil || refundsName != nil {
		t.Fatalf("refunds still exists: %v err=%v", refundsName, err)
	}
	for _, column := range []struct{ table, name string }{
		{"claims", "customer_user_id"},
		{"claim_outcomes", "amount_cents"},
	} {
		var count int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name=$2 AND column_name=$3`, schema, column.table, column.name).Scan(&count); err != nil || count != 0 {
			t.Fatalf("column %s.%s still exists: count=%d err=%v", column.table, column.name, count, err)
		}
	}
	var eventTable, createdColumn, compositeFK, discountObjects int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=$1 AND table_name='claim_events'`, schema).Scan(&eventTable); err != nil || eventTable != 1 {
		t.Fatalf("claim_events count=%d err=%v", eventTable, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='claims' AND column_name='created_by_admin_user_id' AND is_nullable='NO'`, schema).Scan(&createdColumn); err != nil || createdColumn != 1 {
		t.Fatalf("mandatory Claim author count=%d err=%v", createdColumn, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_constraint WHERE conrelid=$1::regclass AND conname='fk_claim_order_item' AND pg_get_constraintdef(oid) LIKE 'FOREIGN KEY (order_id, order_item_id)%'`, schema+".claims").Scan(&compositeFK); err != nil || compositeFK != 1 {
		t.Fatalf("composite Claim FK count=%d err=%v", compositeFK, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=$1 AND table_name ILIKE '%discount%'`, schema).Scan(&discountObjects); err != nil || discountObjects != 0 {
		t.Fatalf("Discount tables count=%d err=%v", discountObjects, err)
	}
}

func assertMigration066RolledBack(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	var applied, createdColumn, refundsTable int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version='066_harden_claims_foundation'`).Scan(&applied); err != nil || applied != 0 {
		t.Fatalf("migration 066 unexpectedly applied: count=%d err=%v", applied, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='claims' AND column_name='created_by_admin_user_id'`).Scan(&createdColumn); err != nil || createdColumn != 0 {
		t.Fatalf("partial Claims DDL found: count=%d err=%v", createdColumn, err)
	}
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name='refunds'`).Scan(&refundsTable); err != nil || refundsTable != 1 {
		t.Fatalf("refunds changed after rollback: count=%d err=%v", refundsTable, err)
	}
}
