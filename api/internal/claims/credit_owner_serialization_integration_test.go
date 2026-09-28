package claims

import (
	"context"
	"fmt"
	"testing"
	"time"

	"foodshop/api/internal/database"
	"foodshop/api/internal/orders"

	"github.com/jackc/pgx/v5"
)

// Les barrières de ces tests imposent les deux ordres de course possibles. Elles prouvent que le
// verrou du propriétaire sérialise création et consommation d'avoirs sans bloquer un autre
// propriétaire.
func TestCreditNoteCreationWinsOwnerLockBeforeSettlementPostgreSQL(t *testing.T) {
	for _, companyOwner := range []bool{false, true} {
		name := "User"
		if companyOwner {
			name = "Company"
		}
		t.Run(name, func(t *testing.T) {
			fixture := newClaimsPostgreSQLFixture(t)
			owner, customerID, createdByID := settlementOwnerFixture(t, fixture, companyOwner)
			sourceOrderID, itemID := fixture.createOrder(t, "creation-wins-source", customerID,
				owner.CompanyID, createdByID, "DELIVERED", "PIECE", "1.000")
			claim := fixture.createClaim(t, sourceOrderID, itemID, "1.000")
			targetOrderID := fixture.createOrderHeader(t, "creation-wins-target", customerID,
				owner.CompanyID, createdByID, "PENDING")
			targetInvoiceID := claimInvoiceID(t, fixture.conn, targetOrderID)

			claimConn := connectClaimsTest(t, fixture)
			settlementConn := connectClaimsTest(t, fixture)
			claimLocked := make(chan struct{})
			releaseClaim := make(chan struct{})
			repository := NewRepository(claimConn)
			claimService := NewService(&pausingCreditOwnerTransactor{
				repository: repository, locked: claimLocked, release: releaseClaim,
			}, repository)

			claimDone := make(chan error, 1)
			go func() {
				_, err := claimService.AcceptClaim(context.Background(), AcceptClaimCommand{
					AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeCreditNote,
				})
				claimDone <- err
			}()
			<-claimLocked

			settlementPID := connectionPID(t, settlementConn)
			totalTTC := claimCents(t, "1351")
			settlementDone := make(chan settlementResult, 1)
			go func() {
				var result orders.CreditSettlement
				err := orders.NewTransactor(settlementConn).WithinTransaction(context.Background(), func(store *orders.TransactionStore) error {
					var settleErr error
					result, settleErr = store.SettleInvoiceCredits(context.Background(), orders.CreditSettlementInvoice{
						ID: targetInvoiceID, TotalTTC: totalTTC,
					}, owner)
					return settleErr
				})
				settlementDone <- settlementResult{settlement: result, err: err}
			}()
			waitForPostgreSQLLock(t, fixture.conn, settlementPID)
			close(releaseClaim)
			if err := <-claimDone; err != nil {
				t.Fatal(err)
			}
			settled := <-settlementDone
			if settled.err != nil || settled.settlement.CreditApplied.PostgreSQLString() != "135" ||
				settled.settlement.AmountDue.PostgreSQLString() != "1216" || len(settled.settlement.Usages) != 1 {
				t.Fatalf("settlement/error=%+v/%v", settled.settlement, settled.err)
			}
			assertCreditSettlementState(t, fixture.conn, targetInvoiceID, "135", "1216", "0", 1)
		})
	}
}

func TestSettlementWinsOwnerLockBeforeCreditNoteCreationPostgreSQL(t *testing.T) {
	for _, companyOwner := range []bool{false, true} {
		name := "User"
		if companyOwner {
			name = "Company"
		}
		t.Run(name, func(t *testing.T) {
			fixture := newClaimsPostgreSQLFixture(t)
			owner, customerID, createdByID := settlementOwnerFixture(t, fixture, companyOwner)
			sourceOrderID, itemID := fixture.createOrder(t, "settlement-wins-source", customerID,
				owner.CompanyID, createdByID, "DELIVERED", "PIECE", "1.000")
			claim := fixture.createClaim(t, sourceOrderID, itemID, "1.000")
			targetOrderID := fixture.createOrderHeader(t, "settlement-wins-target", customerID,
				owner.CompanyID, createdByID, "PENDING")
			targetInvoiceID := claimInvoiceID(t, fixture.conn, targetOrderID)

			settlementConn := connectClaimsTest(t, fixture)
			claimConn := connectClaimsTest(t, fixture)
			settlementLocked := make(chan struct{})
			releaseSettlement := make(chan struct{})
			totalTTC := claimCents(t, "1351")
			settlementDone := make(chan settlementResult, 1)
			go func() {
				var result orders.CreditSettlement
				err := orders.NewTransactor(settlementConn).WithinTransaction(context.Background(), func(store *orders.TransactionStore) error {
					var settleErr error
					result, settleErr = store.SettleInvoiceCredits(context.Background(), orders.CreditSettlementInvoice{
						ID: targetInvoiceID, TotalTTC: totalTTC,
					}, owner)
					if settleErr != nil {
						return settleErr
					}
					close(settlementLocked)
					<-releaseSettlement
					return nil
				})
				settlementDone <- settlementResult{settlement: result, err: err}
			}()
			<-settlementLocked

			repository := NewRepository(claimConn)
			claimService := NewService(repository, repository)
			claimPID := connectionPID(t, claimConn)
			claimDone := make(chan error, 1)
			go func() {
				_, err := claimService.AcceptClaim(context.Background(), AcceptClaimCommand{
					AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeCreditNote,
				})
				claimDone <- err
			}()
			waitForPostgreSQLLock(t, fixture.conn, claimPID)
			close(releaseSettlement)

			settled := <-settlementDone
			if settled.err != nil || settled.settlement.CreditApplied.PostgreSQLString() != "0" ||
				settled.settlement.AmountDue.PostgreSQLString() != "1351" || len(settled.settlement.Usages) != 0 {
				t.Fatalf("settlement/error=%+v/%v", settled.settlement, settled.err)
			}
			if err := <-claimDone; err != nil {
				t.Fatal(err)
			}
			assertCreditSettlementState(t, fixture.conn, targetInvoiceID, "0", "1351", "135", 0)
		})
	}
}

func TestCreditOwnerLockIsNotGlobalPostgreSQL(t *testing.T) {
	for _, test := range []struct {
		name       string
		lockedKind string
		targetKind string
	}{
		{name: "User versus User", lockedKind: "user", targetKind: "user"},
		{name: "Company versus Company", lockedKind: "company", targetKind: "company"},
		{name: "User versus Company", lockedKind: "user", targetKind: "company"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newClaimsPostgreSQLFixture(t)
			lockedOwner := createSettlementOwner(t, fixture, test.lockedKind, "locked")
			targetOwner, customerID, createdByID := createSettlementOwnerWithOrderIdentity(t, fixture, test.targetKind, "target")
			targetOrderID := fixture.createOrderHeader(t, "independent-target", customerID,
				targetOwner.CompanyID, createdByID, "PENDING")
			targetInvoiceID := claimInvoiceID(t, fixture.conn, targetOrderID)

			lockConn := connectClaimsTest(t, fixture)
			targetConn := connectClaimsTest(t, fixture)
			locked := make(chan struct{})
			release := make(chan struct{})
			lockDone := make(chan error, 1)
			repository := NewRepository(lockConn)
			go func() {
				lockDone <- repository.WithinTransaction(context.Background(), func(store TransactionStore) error {
					if err := store.LockCreditOwner(context.Background(), lockedOwner.UserID, lockedOwner.CompanyID); err != nil {
						return err
					}
					close(locked)
					<-release
					return nil
				})
			}()
			<-locked

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			err := orders.NewTransactor(targetConn).WithinTransaction(ctx, func(store *orders.TransactionStore) error {
				_, settleErr := store.SettleInvoiceCredits(ctx, orders.CreditSettlementInvoice{
					ID: targetInvoiceID, TotalTTC: claimCents(t, "1351"),
				}, targetOwner)
				return settleErr
			})
			close(release)
			if lockErr := <-lockDone; lockErr != nil {
				t.Fatal(lockErr)
			}
			if err != nil {
				t.Fatalf("different owners shared a lock: %v", err)
			}
		})
	}
}

type settlementResult struct {
	settlement orders.CreditSettlement
	err        error
}

type pausingCreditOwnerTransactor struct {
	repository *PostgreSQLRepository
	locked     chan struct{}
	release    chan struct{}
}

func (transactor *pausingCreditOwnerTransactor) WithinTransaction(ctx context.Context, fn func(TransactionStore) error) error {
	tx, err := transactor.repository.begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	store := &pausingCreditOwnerStore{
		TransactionStore: &postgresTransactionStore{db: tx}, locked: transactor.locked, release: transactor.release,
	}
	if err := fn(store); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type pausingCreditOwnerStore struct {
	TransactionStore
	locked  chan struct{}
	release chan struct{}
}

func (store *pausingCreditOwnerStore) LockCreditOwner(ctx context.Context, ownerUserID, ownerCompanyID *int64) error {
	if err := store.TransactionStore.LockCreditOwner(ctx, ownerUserID, ownerCompanyID); err != nil {
		return err
	}
	close(store.locked)
	<-store.release
	return nil
}

func settlementOwnerFixture(
	t *testing.T,
	fixture *claimsPostgreSQLFixture,
	company bool,
) (orders.CreditSettlementOwner, int64, int64) {
	t.Helper()
	if company {
		companyID := fixture.createCompany(t)
		return orders.CreditSettlementOwner{CompanyID: &companyID}, fixture.mainUserID, fixture.employeeID
	}
	return orders.CreditSettlementOwner{UserID: &fixture.userID}, fixture.userID, fixture.userID
}

func createSettlementOwner(t *testing.T, fixture *claimsPostgreSQLFixture, kind, suffix string) orders.CreditSettlementOwner {
	t.Helper()
	owner, _, _ := createSettlementOwnerWithOrderIdentity(t, fixture, kind, suffix)
	return owner
}

func createSettlementOwnerWithOrderIdentity(
	t *testing.T,
	fixture *claimsPostgreSQLFixture,
	kind, suffix string,
) (orders.CreditSettlementOwner, int64, int64) {
	t.Helper()
	if kind == "company" {
		mainID := fixture.createUser(t, "USER", "COMPANY", true, suffix+"-main")
		var companyID int64
		if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO companies
			(company_name,address,postal_code,locality,country,email,main_account_user_id)
			VALUES($1,'Street','1000','City','CH',$2,$3) RETURNING id`,
			fmt.Sprintf("Settlement %s %d", suffix, fixture.stamp),
			fmt.Sprintf("settlement-%s-%d@example.invalid", suffix, fixture.stamp), mainID).Scan(&companyID); err != nil {
			t.Fatal(err)
		}
		return orders.CreditSettlementOwner{CompanyID: &companyID}, mainID, mainID
	}
	userID := fixture.createUser(t, "USER", "INDIVIDUAL", true, suffix+"-user")
	return orders.CreditSettlementOwner{UserID: &userID}, userID, userID
}

func connectClaimsTest(t *testing.T, fixture *claimsPostgreSQLFixture) *pgx.Conn {
	t.Helper()
	conn, err := database.Connect(fixture.cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func connectionPID(t *testing.T, conn *pgx.Conn) int32 {
	t.Helper()
	var pid int32
	if err := conn.QueryRow(context.Background(), `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

func waitForPostgreSQLLock(t *testing.T, observer *pgx.Conn, pid int32) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		if err := observer.QueryRow(context.Background(), `SELECT COALESCE(wait_event_type='Lock',FALSE)
			FROM pg_stat_activity WHERE pid=$1`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("backend %d did not wait on a PostgreSQL lock", pid)
}

func claimInvoiceID(t *testing.T, conn *pgx.Conn, orderID int64) int64 {
	t.Helper()
	var invoiceID int64
	if err := conn.QueryRow(context.Background(), `SELECT id FROM invoices WHERE order_id=$1`, orderID).Scan(&invoiceID); err != nil {
		t.Fatal(err)
	}
	return invoiceID
}

func claimCents(t *testing.T, value string) orders.Cents {
	t.Helper()
	amount, err := orders.ParseCents(value)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func assertCreditSettlementState(
	t *testing.T,
	conn *pgx.Conn,
	invoiceID int64,
	wantApplied, wantDue, wantCreditRemaining string,
	wantUsages int,
) {
	t.Helper()
	var applied, due string
	var usages int
	if err := conn.QueryRow(context.Background(), `SELECT credit_applied_cents::text,amount_due_cents::text,
		(SELECT COUNT(*) FROM credit_note_usages WHERE invoice_id=invoices.id)
		FROM invoices WHERE id=$1`, invoiceID).Scan(&applied, &due, &usages); err != nil {
		t.Fatal(err)
	}
	var remaining string
	if err := conn.QueryRow(context.Background(), `SELECT remaining_amount_cents::text
		FROM credit_notes ORDER BY id DESC LIMIT 1`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if applied != wantApplied || due != wantDue || remaining != wantCreditRemaining || usages != wantUsages {
		t.Fatalf("state applied/due/remaining/usages=%s/%s/%s/%d want=%s/%s/%s/%d",
			applied, due, remaining, usages, wantApplied, wantDue, wantCreditRemaining, wantUsages)
	}
}
