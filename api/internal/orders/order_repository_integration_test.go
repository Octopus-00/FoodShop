package orders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type orderIntegrationFixture struct {
	pool                 *pgxpool.Pool
	ownerID              int64
	otherOwnerID         int64
	categoryID           int64
	subcategoryID        int64
	companyCategoryID    int64
	companySubcategoryID int64
	taxID                int64
	productIDs           []int64
	stamp                int64
}

func TestOrderRepositoryAtomicPersistencePostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	transactor := NewTransactor(fixture.pool)

	t.Run("complete pending order", func(t *testing.T) {
		record := fixture.orderRecord(t, "complete", fixture.ownerID, 1)
		itemRecords := fixture.itemRecords(t)
		var stockBefore string
		if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stockBefore); err != nil {
			t.Fatal(err)
		}
		var order Order
		var items []OrderItem
		if err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			items, err = store.InsertOrderItems(ctx, order.ID, itemRecords)
			if err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, fixture.ownerID)
			return err
		}); err != nil {
			t.Fatal(err)
		}

		assertOrderPersistenceCounts(t, fixture.pool, order.ID, len(itemRecords), len(itemRecords), 1)
		var status, paymentStatus string
		if err := fixture.pool.QueryRow(ctx, `SELECT status::text,payment_status::text FROM orders WHERE id=$1`, order.ID).Scan(&status, &paymentStatus); err != nil || status != "PENDING" || paymentStatus != "PENDING" {
			t.Fatalf("états initiaux=%s/%s err=%v", status, paymentStatus, err)
		}
		assertNoSaleOrInvoice(t, fixture.pool, order.ID, items)

		var stockAfter string
		if err := fixture.pool.QueryRow(ctx, `SELECT quantity::text FROM stocks WHERE product_id=$1`, fixture.productIDs[0]).Scan(&stockAfter); err != nil {
			t.Fatal(err)
		}
		if stockBefore != "10.000" || stockAfter != stockBefore {
			t.Fatalf("Stock modifié par création PENDING: avant=%s après=%s", stockBefore, stockAfter)
		}

		mustCustomerExec(t, fixture.pool, `UPDATE users SET first_name='Modifié' WHERE id=$1`, fixture.ownerID)
		mustCustomerExec(t, fixture.pool, `UPDATE products SET name='Produit modifié' WHERE id=$1`, fixture.productIDs[0])
		var customerName, productName string
		if err := fixture.pool.QueryRow(ctx, `SELECT customer_name FROM orders WHERE id=$1`, order.ID).Scan(&customerName); err != nil {
			t.Fatal(err)
		}
		if err := fixture.pool.QueryRow(ctx, `SELECT product_name FROM order_items WHERE order_id=$1 AND product_id=$2`, order.ID, fixture.productIDs[0]).Scan(&productName); err != nil {
			t.Fatal(err)
		}
		if customerName != "Client snapshot" || productName != "Produit snapshot 1" {
			t.Fatalf("snapshots mutés: customer=%q product=%q", customerName, productName)
		}

		_, deleteErr := fixture.pool.Exec(ctx, `DELETE FROM products WHERE id=$1`, fixture.productIDs[0])
		if deleteErr == nil {
			t.Fatal("Product PENDING supprimé malgré la garde 047")
		}
	})

	t.Run("item failure rolls everything back", func(t *testing.T) {
		record := fixture.orderRecord(t, "item-rollback", fixture.ownerID, 2)
		badItem := fixture.itemRecords(t)[0]
		badItem.ProductID = -999999
		var rolledBackOrderID int64
		err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			order, err := store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			rolledBackOrderID = order.ID
			_, err = store.InsertOrderItems(ctx, order.ID, []CreateOrderItemRecord{badItem})
			return err
		})
		if !errors.Is(err, ErrProductNotFound) {
			t.Fatalf("erreur Item=%v", err)
		}
		assertOrderAbsent(t, fixture.pool, record.OrderNumber, rolledBackOrderID)
	})

	t.Run("event failure rolls order items and guards back", func(t *testing.T) {
		record := fixture.orderRecord(t, "event-rollback", fixture.ownerID, 3)
		var rolledBackOrderID int64
		err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			order, err := store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			rolledBackOrderID = order.ID
			if _, err = store.InsertOrderItems(ctx, order.ID, fixture.itemRecords(t)); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, -999999)
			return err
		})
		if err == nil {
			t.Fatal("Event invalide accepté")
		}
		assertOrderAbsent(t, fixture.pool, record.OrderNumber, rolledBackOrderID)
	})

	t.Run("invalid number is not a collision", func(t *testing.T) {
		record := fixture.orderRecord(t, "invalid-number", fixture.ownerID, 4)
		record.OrderNumber = "INVALID"
		err := transactor.WithinTransaction(ctx, func(store *TransactionStore) error {
			_, err := store.InsertOrder(ctx, record)
			return err
		})
		if err == nil || errors.Is(err, ErrOrderNumberConflict) || errors.Is(err, ErrIdempotencyKeyConflict) {
			t.Fatalf("CHECK format mal classé: %v", err)
		}
	})
}

func TestInsertOrderIdempotencyConcurrencyPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()

	t.Run("same hash", func(t *testing.T) {
		hash := checkoutHashByte(0x11)
		winner := fixture.orderRecordWithHash(t, "race-same", fixture.ownerID, 10, hash)
		loser := fixture.orderRecordWithHash(t, "race-same", fixture.ownerID, 11, hash)
		winningOrder := runIdempotencyRace(t, fixture, winner, loser)
		result := findIdempotencyAfterRace(t, fixture.pool, fixture.ownerID, winner.IdempotencyKey, hash)
		match, ok := result.(IdempotencyMatch)
		if !ok || match.Order.ID != winningOrder.ID {
			t.Fatalf("relecture gagnante=%+v", result)
		}
	})

	t.Run("different hash", func(t *testing.T) {
		winnerHash, loserHash := checkoutHashByte(0x21), checkoutHashByte(0x22)
		winner := fixture.orderRecordWithHash(t, "race-different", fixture.ownerID, 12, winnerHash)
		loser := fixture.orderRecordWithHash(t, "race-different", fixture.ownerID, 13, loserHash)
		winningOrder := runIdempotencyRace(t, fixture, winner, loser)
		result := findIdempotencyAfterRace(t, fixture.pool, fixture.ownerID, winner.IdempotencyKey, loserHash)
		mismatch, ok := result.(IdempotencyMismatch)
		if !ok || mismatch.ExistingOrderID != winningOrder.ID {
			t.Fatalf("mismatch après course=%+v", result)
		}
	})

	t.Run("same key different owners", func(t *testing.T) {
		hash := checkoutHashByte(0x31)
		first := fixture.orderRecordWithHash(t, "owners", fixture.ownerID, 14, hash)
		second := fixture.orderRecordWithHash(t, "owners", fixture.otherOwnerID, 15, hash)
		for _, record := range []CreateOrderRecord{first, second} {
			if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
				_, err := store.InsertOrder(ctx, record)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		var count int
		if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE idempotency_key=$1`, first.IdempotencyKey).Scan(&count); err != nil || count != 2 {
			t.Fatalf("espaces propriétaires: count=%d err=%v", count, err)
		}
	})

	t.Run("order number collision", func(t *testing.T) {
		first := fixture.orderRecord(t, "number-a", fixture.ownerID, 16)
		second := fixture.orderRecord(t, "number-b", fixture.ownerID, 17)
		second.OrderNumber = first.OrderNumber
		if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			_, err := store.InsertOrder(ctx, first)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			_, err := store.InsertOrder(ctx, second)
			return err
		})
		if !errors.Is(err, ErrOrderNumberConflict) || errors.Is(err, ErrIdempotencyKeyConflict) {
			t.Fatalf("collision numéro mal classée: %v", err)
		}
	})
}

func runIdempotencyRace(
	t *testing.T,
	fixture orderIntegrationFixture,
	winnerRecord CreateOrderRecord,
	loserRecord CreateOrderRecord,
) Order {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	txA, err := fixture.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	storeA := &TransactionStore{db: txA}
	winner, err := storeA.InsertOrder(ctx, winnerRecord)
	if err != nil {
		_ = txA.Rollback(ctx)
		t.Fatal(err)
	}
	items, err := storeA.InsertOrderItems(ctx, winner.ID, fixture.itemRecords(t))
	if err != nil {
		_ = txA.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err = storeA.InsertCreatedEvent(ctx, winner.ID, fixture.ownerID); err != nil {
		_ = txA.Rollback(ctx)
		t.Fatal(err)
	}

	txB, err := fixture.pool.Begin(ctx)
	if err != nil {
		_ = txA.Rollback(ctx)
		t.Fatal(err)
	}
	loserDone := make(chan error, 1)
	go func() {
		_, insertErr := (&TransactionStore{db: txB}).InsertOrder(ctx, loserRecord)
		loserDone <- insertErr
	}()
	select {
	case early := <-loserDone:
		_ = txA.Rollback(ctx)
		_ = txB.Rollback(ctx)
		t.Fatalf("la collision n'a pas attendu la transaction gagnante: %v", early)
	case <-time.After(150 * time.Millisecond):
	}
	if err := txA.Commit(ctx); err != nil {
		_ = txB.Rollback(ctx)
		t.Fatal(err)
	}
	loserErr := <-loserDone
	if !errors.Is(loserErr, ErrIdempotencyKeyConflict) || errors.Is(loserErr, ErrOrderNumberConflict) {
		_ = txB.Rollback(ctx)
		t.Fatalf("transaction perdante=%v", loserErr)
	}
	if err := txB.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		t.Fatal(err)
	}
	assertOrderPersistenceCounts(t, fixture.pool, winner.ID, len(items), len(items), 1)
	var count int
	if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE customer_user_id=$1 AND idempotency_key=$2`, fixture.ownerID, winnerRecord.IdempotencyKey).Scan(&count); err != nil || count != 1 {
		t.Fatalf("nombre Orders après course=%d err=%v", count, err)
	}
	return winner
}

func findIdempotencyAfterRace(t *testing.T, pool *pgxpool.Pool, ownerID int64, key string, hash [32]byte) IdempotencyResult {
	t.Helper()
	var result IdempotencyResult
	err := NewTransactor(pool).WithinTransaction(context.Background(), func(store *TransactionStore) error {
		var err error
		result, err = store.FindByIdempotencyKey(context.Background(), ownerID, key, hash)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func newOrderIntegrationFixture(t *testing.T) orderIntegrationFixture {
	t.Helper()
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil {
		t.Fatal("chargement de la configuration de test impossible")
	}
	cfg := config.Load()
	if cfg.DBName != "foodshop" {
		t.Fatalf("base de test interdite: %q", cfg.DBName)
	}
	ctx := context.Background()
	pool, err := database.ConnectPool(ctx, cfg)
	if err != nil {
		t.Fatal("connexion PostgreSQL impossible")
	}
	fixture := orderIntegrationFixture{pool: pool, stamp: time.Now().UnixNano()}
	insertUser := func(label string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO users
            (customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active)
            VALUES ($1,$2,'fixture-not-a-password','Client','Test','INDIVIDUAL','USER','Rue 1','1000','Lausanne','CH',TRUE)
            RETURNING id`, fmt.Sprintf("47D8-%d-%s", fixture.stamp, label), fmt.Sprintf("47d8-%d-%s@example.invalid", fixture.stamp, label)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	fixture.ownerID, fixture.otherOwnerID = insertUser("owner"), insertUser("other")
	mustScanCatalog(t, pool, `INSERT INTO categories(name) VALUES ($1) RETURNING id`, &fixture.categoryID, fmt.Sprintf("47D8 Category %d", fixture.stamp))
	mustScanCatalog(t, pool, `INSERT INTO subcategories(category_id,name) VALUES ($1,$2) RETURNING id`, &fixture.subcategoryID, fixture.categoryID, fmt.Sprintf("47D8 Subcategory %d", fixture.stamp))
	mustScanCatalog(t, pool, `INSERT INTO categories(customer_type,name) VALUES ('COMPANY',$1) RETURNING id`, &fixture.companyCategoryID, fmt.Sprintf("47D8 Company Category %d", fixture.stamp))
	mustScanCatalog(t, pool, `INSERT INTO subcategories(customer_type,category_id,name) VALUES ('COMPANY',$1,$2) RETURNING id`, &fixture.companySubcategoryID, fixture.companyCategoryID, fmt.Sprintf("47D8 Company Subcategory %d", fixture.stamp))
	mustScanCatalog(t, pool, `INSERT INTO tax_categories(name,rate,active) VALUES ($1,8.10,TRUE) RETURNING id`, &fixture.taxID, fmt.Sprintf("47D8 Tax %d", fixture.stamp))
	for index := 1; index <= 2; index++ {
		var productID int64
		mustScanCatalog(t, pool, `INSERT INTO products
            (reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
            VALUES ($1,$2,$3,$4,$5,'KG',$6,0,TRUE) RETURNING id`, &productID,
			fmt.Sprintf("47D8-%d-%d", fixture.stamp, index), fmt.Sprintf("Produit fixture %d", index),
			fixture.categoryID, fixture.subcategoryID, 100*index, fixture.taxID)
		fixture.productIDs = append(fixture.productIDs, productID)
		mustCustomerExec(t, pool, `INSERT INTO catalog_product_publications
            (product_id,customer_type,category_id,subcategory_id,price_cents,active)
            VALUES ($1,'COMPANY',$2,$3,$4,TRUE)`, productID, fixture.companyCategoryID, fixture.companySubcategoryID, 100*index)
		mustCustomerExec(t, pool, `INSERT INTO stocks(product_id,quantity) VALUES ($1,10.000)`, productID)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM stock_movements WHERE order_item_id IN (SELECT item.id FROM order_items item JOIN orders o ON o.id=item.order_id WHERE o.customer_user_id=ANY($1))`, []int64{fixture.ownerID, fixture.otherOwnerID})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM invoices WHERE order_id IN (SELECT id FROM orders WHERE customer_user_id=ANY($1))`, []int64{fixture.ownerID, fixture.otherOwnerID})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM orders WHERE customer_user_id=ANY($1)`, []int64{fixture.ownerID, fixture.otherOwnerID})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM products WHERE id=ANY($1)`, fixture.productIDs)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM subcategories WHERE id=$1`, fixture.subcategoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM subcategories WHERE id=$1`, fixture.companySubcategoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM categories WHERE id=$1`, fixture.categoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM categories WHERE id=$1`, fixture.companyCategoryID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_categories WHERE id=$1`, fixture.taxID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM users WHERE id=ANY($1)`, []int64{fixture.ownerID, fixture.otherOwnerID})
		pool.Close()
	})
	return fixture
}

func (fixture orderIntegrationFixture) orderRecord(t *testing.T, key string, ownerID, variant int64) CreateOrderRecord {
	return fixture.orderRecordWithHash(t, key, ownerID, variant, checkoutHashByte(byte(variant)))
}

func (fixture orderIntegrationFixture) orderRecordWithHash(t *testing.T, key string, ownerID, variant int64, hash [32]byte) CreateOrderRecord {
	t.Helper()
	name, email := "Client snapshot", "snapshot@example.invalid"
	return CreateOrderRecord{
		OrderNumber: fmt.Sprintf("FS-20260906-%06X", (ownerID+variant*1000)%0x1000000),
		Customer: ResolvedCustomer{
			CustomerUserID: ownerID, CreatedByUserID: ownerID, CustomerType: OrderCustomerTypeIndividual, PaymentMode: PaymentModeDelivery,
			CustomerName: &name, CustomerEmail: &email,
			DeliveryAddress: "Rue snapshot 1", DeliveryPostalCode: "1000",
			DeliveryLocality: "Lausanne", DeliveryCountry: "CH",
		},
		Status: OrderStatusPending, PaymentStatus: PaymentStatusPending,
		PlannedDeliveryDate: time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC),
		IdempotencyKey:      key, IdempotencyRequestHash: hash,
		TotalHTExact: persistedExactForRepositoryTest(t, "250.000", maxTotalMilliCents),
		TotalHT:      persistedCentsForRepositoryTest(t, 250), TotalVAT: persistedCentsForRepositoryTest(t, 20),
		CashRounding: 0, TotalTTC: persistedCentsForRepositoryTest(t, 270),
		TTCRoundingPolicy: TTCRoundingPolicyCash005,
	}
}

func (fixture orderIntegrationFixture) itemRecords(t *testing.T) []CreateOrderItemRecord {
	t.Helper()
	result := make([]CreateOrderItemRecord, 0, len(fixture.productIDs))
	for index, productID := range fixture.productIDs {
		detail, origin := fmt.Sprintf("Détail snapshot %d", index+1), "CH"
		record := orderItemRecordForRepositoryTest(t, productID, fmt.Sprintf("SNAP-%d", index+1), &detail, &origin)
		record.ProductName = fmt.Sprintf("Produit snapshot %d", index+1)
		record.UnitPrice = UnitPriceCents(100)
		record.LineHTExact = persistedExactForRepositoryTest(t, "125.000", maxLineMilliCents)
		record.LineTotal = persistedCentsForRepositoryTest(t, 125)
		result = append(result, record)
	}
	return result
}

func checkoutHashByte(value byte) [32]byte {
	var hash [32]byte
	hash[0] = value
	return hash
}

func assertOrderPersistenceCounts(t *testing.T, pool *pgxpool.Pool, orderID int64, itemCount, guardCount, eventCount int) {
	t.Helper()
	ctx := context.Background()
	var items, guards, events int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_items WHERE order_id=$1`, orderID).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pending_order_products WHERE order_id=$1`, orderID).Scan(&guards); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1 AND event_type='CREATED'`, orderID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if items != itemCount || guards != guardCount || events != eventCount {
		t.Fatalf("persistance partielle: items=%d guards=%d events=%d", items, guards, events)
	}
}

func assertOrderAbsent(t *testing.T, pool *pgxpool.Pool, number string, orderID int64) {
	t.Helper()
	var orders, items, guards, events int
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE order_number=$1`, number).Scan(&orders); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_items WHERE order_id=$1`, orderID).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pending_order_products WHERE order_id=$1`, orderID).Scan(&guards); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM order_events WHERE order_id=$1`, orderID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || items != 0 || guards != 0 || events != 0 {
		t.Fatalf("rollback incomplet: orders=%d items=%d guards=%d events=%d", orders, items, guards, events)
	}
}

func assertNoSaleOrInvoice(t *testing.T, pool *pgxpool.Pool, orderID int64, items []OrderItem) {
	t.Helper()
	ctx := context.Background()
	itemIDs := make([]int64, 0, len(items))
	for _, item := range items {
		itemIDs = append(itemIDs, item.ID)
	}
	var sales, invoices, invoiceItems, summaries int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE movement_type='SALE' AND order_item_id=ANY($1)`, itemIDs).Scan(&sales); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id=$1`, orderID).Scan(&invoices); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoice_items WHERE invoice_id IN (SELECT id FROM invoices WHERE order_id=$1)`, orderID).Scan(&invoiceItems); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoice_vat_summaries WHERE invoice_id IN (SELECT id FROM invoices WHERE order_id=$1)`, orderID).Scan(&summaries); err != nil {
		t.Fatal(err)
	}
	if sales != 0 || invoices != 0 || invoiceItems != 0 || summaries != 0 {
		t.Fatalf("effets prématurés: sale=%d invoices=%d items=%d summaries=%d", sales, invoices, invoiceItems, summaries)
	}
}
