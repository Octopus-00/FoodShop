package orders

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOrderReaderOwnershipAndHistoryPostgreSQL(t *testing.T) {
	fixture := newOrderIntegrationFixture(t)
	ctx := context.Background()
	page := OrderPage{Limit: 100, Offset: 0}

	persist := func(record CreateOrderRecord, items []CreateOrderItemRecord) Order {
		var order Order
		err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			order, err = store.InsertOrder(ctx, record)
			if err != nil {
				return err
			}
			if _, err = store.InsertOrderItems(ctx, order.ID, items); err != nil {
				return err
			}
			_, err = store.InsertCreatedEvent(ctx, order.ID, record.Customer.CreatedByUserID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return order
	}
	list := func(call func(*TransactionStore) ([]Order, error)) []Order {
		var result []Order
		if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
			var err error
			result, err = call(store)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return result
	}

	// Individual A possède deux Orders ; B en possède une dans un espace séparé.
	items := fixture.itemRecords(t)[:1]
	individualA1 := persist(fixture.orderRecord(t, "reader-a1", fixture.ownerID, 101), items)
	individualA2 := persist(fixture.orderRecord(t, "reader-a2", fixture.ownerID, 102), items)
	persist(fixture.orderRecord(t, "reader-b1", fixture.otherOwnerID, 103), items)
	individualOrders := list(func(store *TransactionStore) ([]Order, error) {
		return store.ListByCustomer(ctx, fixture.ownerID, page)
	})
	if len(individualOrders) != 2 || individualOrders[0].ID != individualA2.ID || individualOrders[1].ID != individualA1.ID {
		t.Fatalf("ownership Individual incorrect: %+v", orderIDs(individualOrders))
	}

	// Les gagnantes des deux courses restent accessibles par les lectures
	// ordinaires, qu'une relecture produise Match ou Mismatch.
	sameHash := checkoutHashByte(0x71)
	sameWinner := runIdempotencyRace(t, fixture,
		fixture.orderRecordWithHash(t, "reader-race-same", fixture.ownerID, 108, sameHash),
		fixture.orderRecordWithHash(t, "reader-race-same", fixture.ownerID, 109, sameHash),
	)
	differentWinnerHash, differentLoserHash := checkoutHashByte(0x72), checkoutHashByte(0x73)
	differentWinner := runIdempotencyRace(t, fixture,
		fixture.orderRecordWithHash(t, "reader-race-different", fixture.ownerID, 110, differentWinnerHash),
		fixture.orderRecordWithHash(t, "reader-race-different", fixture.ownerID, 111, differentLoserHash),
	)
	if _, ok := findIdempotencyAfterRace(t, fixture.pool, fixture.ownerID, "reader-race-same", sameHash).(IdempotencyMatch); !ok {
		t.Fatal("course même hash non relue comme Match")
	}
	if _, ok := findIdempotencyAfterRace(t, fixture.pool, fixture.ownerID, "reader-race-different", differentLoserHash).(IdempotencyMismatch); !ok {
		t.Fatal("course hash différent non relue comme Mismatch")
	}
	individualOrders = list(func(store *TransactionStore) ([]Order, error) {
		return store.ListByCustomer(ctx, fixture.ownerID, page)
	})
	if !containsOrderID(individualOrders, sameWinner.ID) || !containsOrderID(individualOrders, differentWinner.ID) {
		t.Fatalf("Orders gagnantes absentes de ListByCustomer: %+v", orderIDs(individualOrders))
	}

	mainID := insertReaderUser(t, fixture.pool, fixture.stamp, "main", "COMPANY", "USER")
	employeeA := insertReaderUser(t, fixture.pool, fixture.stamp, "employee-a", "INDIVIDUAL", "EMPLOYEE")
	employeeB := insertReaderUser(t, fixture.pool, fixture.stamp, "employee-b", "INDIVIDUAL", "EMPLOYEE")
	var companyID int64
	if err := fixture.pool.QueryRow(ctx, `INSERT INTO companies
        (company_name,address,postal_code,locality,country,phone,email,active,main_account_user_id)
        VALUES ('Company snapshot','Rue Company 1','2000','Neuchâtel','CH','+41000000000','company@example.invalid',TRUE,$1)
        RETURNING id`, mainID).Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	mustCustomerExec(t, fixture.pool, `INSERT INTO company_employee_permissions(company_id,employee_user_id,active) VALUES ($1,$2,TRUE),($1,$3,TRUE)`, companyID, employeeA, employeeB)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = fixture.pool.Exec(cleanupCtx, `DELETE FROM orders WHERE customer_user_id=$1`, mainID)
		_, _ = fixture.pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id=$1`, companyID)
		_, _ = fixture.pool.Exec(cleanupCtx, `DELETE FROM users WHERE id=ANY($1)`, []int64{mainID, employeeA, employeeB})
	})

	companyRecord := func(key string, actorID, variant int64) CreateOrderRecord {
		record := fixture.orderRecord(t, key, mainID, variant)
		record.Customer.CompanyID = &companyID
		record.Customer.CreatedByUserID = actorID
		record.Customer.CustomerType = OrderCustomerTypeCompany
		record.Customer.PaymentMode = PaymentModeInvoice
		name, number := "Company snapshot", fmt.Sprintf("47D9-COMPANY-%d", fixture.stamp)
		email, phone := "company-snapshot@example.invalid", "+41999999999"
		record.Customer.CustomerName = &name
		record.Customer.CustomerNumber = &number
		record.Customer.CustomerEmail = &email
		record.Customer.CustomerPhone = &phone
		record.Customer.DeliveryAddress = "Rue Company snapshot 1"
		return record
	}
	mainOrder := persist(companyRecord("company-main", mainID, 104), items)
	employeeAOrder := persist(companyRecord("company-employee-a", employeeA, 105), items)
	employeeBOrder := persist(companyRecord("company-employee-b", employeeB, 106), items)

	companyOrders := list(func(store *TransactionStore) ([]Order, error) {
		return store.ListByCompany(ctx, companyID, page)
	})
	if len(companyOrders) != 3 {
		t.Fatalf("Company ne voit pas toutes ses Orders: %+v", orderIDs(companyOrders))
	}
	employeeAOrders := list(func(store *TransactionStore) ([]Order, error) {
		return store.ListByCreator(ctx, employeeA, page)
	})
	if len(employeeAOrders) != 1 || employeeAOrders[0].ID != employeeAOrder.ID {
		t.Fatalf("historique Employee A incorrect: %+v", orderIDs(employeeAOrders))
	}
	mainCreated := list(func(store *TransactionStore) ([]Order, error) {
		return store.ListByCreator(ctx, mainID, page)
	})
	if len(mainCreated) != 1 || mainCreated[0].ID != mainOrder.ID {
		t.Fatalf("filtre creator du compte principal incorrect: %+v", orderIDs(mainCreated))
	}
	if employeeBOrder.ID == employeeAOrder.ID {
		t.Fatal("fixtures Employee confondues")
	}

	mustCustomerExec(t, fixture.pool, `UPDATE company_employee_permissions SET active=FALSE WHERE company_id=$1 AND employee_user_id=$2`, companyID, employeeA)
	employeeAOrders = list(func(store *TransactionStore) ([]Order, error) {
		return store.ListByCreator(ctx, employeeA, page)
	})
	if len(employeeAOrders) != 1 || employeeAOrders[0].ID != employeeAOrder.ID {
		t.Fatal("désactivation Permission a effacé l'historique Employee")
	}

	var detail OrderDetail
	if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		before, err := ParseQuantity("1.000")
		if err != nil {
			return err
		}
		after, err := ParseQuantity("2.500")
		if err != nil {
			return err
		}
		inputs := make([]OrderEventInput, 0, 3)
		added, err := NewItemAddedEventInput(9007199254740993, 9007199254740994, "SNAP-REF", "Produit snapshot", before)
		if err != nil {
			return err
		}
		updated, err := NewItemUpdatedEventInput(9007199254740993, 9007199254740994, "SNAP-REF", "Produit snapshot", before, after)
		if err != nil {
			return err
		}
		removed, err := NewItemRemovedEventInput(9007199254740993, 9007199254740994, "SNAP-REF", "Produit snapshot", after)
		if err != nil {
			return err
		}
		inputs = append(inputs, added, updated, removed)
		for _, input := range inputs {
			if _, err := store.InsertDetailedOrderEvent(ctx, employeeAOrder.ID, employeeA, input); err != nil {
				return err
			}
		}
		detail, err = store.GetOrderDetail(ctx, employeeAOrder.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if detail.Order.ID != employeeAOrder.ID || len(detail.Items) != 1 || len(detail.Events) != 4 ||
		detail.Events[0].EventType != OrderEventCreated ||
		detail.Events[1].EventType != OrderEventItemAdded ||
		detail.Events[2].EventType != OrderEventItemUpdated ||
		detail.Events[3].EventType != OrderEventItemRemoved ||
		detail.Events[1].Item == nil || detail.Events[1].Item.OrderItemID != 9007199254740993 ||
		detail.Events[2].Item == nil || detail.Events[2].Item.QuantityBefore.PostgreSQLString() != "1.000" || detail.Events[2].Item.QuantityAfter.PostgreSQLString() != "2.500" ||
		detail.Events[3].Item == nil || detail.Events[3].Item.ProductReference != "SNAP-REF" || detail.Events[3].Item.QuantityAfter != nil {
		t.Fatalf("OrderDetail incomplet: %+v", detail)
	}

	// Les modifications ultérieures de User/Company ne changent pas les snapshots.
	mustCustomerExec(t, fixture.pool, `UPDATE users SET email='changed@example.invalid',phone='+41111111111',address='Adresse changée' WHERE id=$1`, mainID)
	mustCustomerExec(t, fixture.pool, `UPDATE companies SET company_name='Company modifiée',address='Rue modifiée' WHERE id=$1`, companyID)
	if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		var err error
		detail.Order, err = store.GetOrder(ctx, employeeAOrder.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if detail.Order.CustomerName == nil || *detail.Order.CustomerName != "Company snapshot" ||
		detail.Order.CustomerEmail == nil || *detail.Order.CustomerEmail != "company-snapshot@example.invalid" ||
		detail.Order.DeliveryAddress != "Rue Company snapshot 1" {
		t.Fatalf("snapshots Company modifiés: %+v", detail.Order)
	}

	// Une Order sortie de PENDING perd ses guards ; le Product peut alors être
	// supprimé et l'Item historique garde tous ses snapshots avec product_id NULL.
	historicalProduct := insertHistoricalReaderProduct(t, fixture)
	var historicalOrderID int64
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if historicalOrderID != 0 {
			_, _ = fixture.pool.Exec(cleanupCtx, `DELETE FROM orders WHERE id=$1`, historicalOrderID)
		}
		_, _ = fixture.pool.Exec(cleanupCtx, `DELETE FROM products WHERE id=$1`, historicalProduct)
	})
	historicalRecord := fixture.orderRecord(t, "historical-product", fixture.ownerID, 107)
	historicalItem := fixture.itemRecords(t)[0]
	historicalItem.ProductID = historicalProduct
	historicalItem.ProductReference = "HIST-REF"
	historicalItem.ProductName = "Produit historique"
	historical := persist(historicalRecord, []CreateOrderItemRecord{historicalItem})
	historicalOrderID = historical.ID
	mustCustomerExec(t, fixture.pool, `UPDATE orders SET status='VALIDATED' WHERE id=$1`, historical.ID)
	var guards int
	if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pending_order_products WHERE order_id=$1`, historical.ID).Scan(&guards); err != nil || guards != 0 {
		t.Fatalf("guards après sortie PENDING=%d err=%v", guards, err)
	}
	mustCustomerExec(t, fixture.pool, `DELETE FROM products WHERE id=$1`, historicalProduct)
	var historicalItems []OrderItem
	if err := NewTransactor(fixture.pool).WithinTransaction(ctx, func(store *TransactionStore) error {
		var err error
		historicalItems, err = store.GetOrderItems(ctx, historical.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(historicalItems) != 1 || historicalItems[0].ProductID != nil ||
		historicalItems[0].ProductReference != "HIST-REF" || historicalItems[0].ProductName != "Produit historique" ||
		historicalItems[0].ProductUnit != historicalItem.ProductUnit || historicalItems[0].Quantity.PostgreSQLString() != historicalItem.Quantity.PostgreSQLString() ||
		historicalItems[0].UnitPrice != historicalItem.UnitPrice || historicalItems[0].VATRate.PostgreSQLString() != historicalItem.VATRate.PostgreSQLString() {
		t.Fatalf("Item historique incomplet: %+v", historicalItems)
	}

	// Toutes les créations de cette matrice restent sans SALE ni Invoice.
	var sales, invoices int
	if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE movement_type='SALE' AND order_item_id IN
        (SELECT id FROM order_items WHERE order_id IN ($1,$2,$3))`, mainOrder.ID, employeeAOrder.ID, employeeBOrder.ID).Scan(&sales); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pool.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE order_id IN ($1,$2,$3)`, mainOrder.ID, employeeAOrder.ID, employeeBOrder.ID).Scan(&invoices); err != nil {
		t.Fatal(err)
	}
	if sales != 0 || invoices != 0 {
		t.Fatalf("effets prématurés: SALE=%d Invoice=%d", sales, invoices)
	}
}

func insertReaderUser(t *testing.T, pool *pgxpool.Pool, stamp int64, label, customerType, role string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `INSERT INTO users
        (customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active)
        VALUES ($1,$2,'fixture-not-a-password','Reader','Test',$3,$4,'Rue 1','1000','Lausanne','CH',TRUE)
        RETURNING id`, fmt.Sprintf("47D9-%d-%s", stamp, label), fmt.Sprintf("47d9-%d-%s@example.invalid", stamp, label), customerType, role).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func insertHistoricalReaderProduct(t *testing.T, fixture orderIntegrationFixture) int64 {
	t.Helper()
	var id int64
	mustScanCatalog(t, fixture.pool, `INSERT INTO products
        (reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock,active)
        VALUES ($1,'Produit historique courant',$2,$3,100,'KG',$4,0,TRUE) RETURNING id`, &id,
		fmt.Sprintf("47D9-HIST-%d", fixture.stamp), fixture.categoryID, fixture.subcategoryID, fixture.taxID)
	mustCustomerExec(t, fixture.pool, `INSERT INTO stocks(product_id,quantity) VALUES ($1,10.000)`, id)
	return id
}

func orderIDs(orders []Order) []int64 {
	ids := make([]int64, len(orders))
	for index, order := range orders {
		ids[index] = order.ID
	}
	return ids
}

func containsOrderID(orders []Order, id int64) bool {
	for _, order := range orders {
		if order.ID == id {
			return true
		}
	}
	return false
}
