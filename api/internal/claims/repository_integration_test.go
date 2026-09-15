package claims

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
)

func TestClaimsRepositoryCreateAndReadPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "individual", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	description := "Qualité historique"

	claim, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{
		AdminUserID: fixture.adminID, OrderID: orderID, OrderItemID: itemID,
		ClaimedQuantity: "1.250", Reason: ClaimReasonQualityProblem, Description: &description,
	})
	if err != nil {
		t.Fatal(err)
	}
	if claim.Status != ClaimStatusOpen || claim.ClaimedQuantity.PostgreSQLString() != "1.250" ||
		claim.CreatedByAdminUserID != fixture.adminID || claim.Description == nil || *claim.Description != description {
		t.Fatalf("Claim=%+v", claim)
	}
	var eventCount, outcomeCount int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_events WHERE claim_id=$1 AND event_type='CREATED'`, claim.ID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_outcomes WHERE claim_id=$1`, claim.ID).Scan(&outcomeCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 || outcomeCount != 0 {
		t.Fatalf("events/outcomes=%d/%d", eventCount, outcomeCount)
	}

	detail, err := fixture.service.GetClaim(context.Background(), claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Summary.OrderNumber == "" || detail.Summary.CustomerUserID != fixture.userID || detail.Summary.CompanyID != nil ||
		detail.Summary.CreatedByUserID != fixture.userID || detail.Item.ProductReference == "" ||
		detail.Item.ProductName != "Snapshot individual" || detail.Item.ProductDetail == nil ||
		detail.Item.ProductOrigin == nil || detail.Item.ProductUnit != "KG" ||
		detail.Item.OrderedQuantity.PostgreSQLString() != "10.000" || detail.Item.UnitPriceCents != 125 ||
		detail.Item.VATRate.PostgreSQLString() != "8.10" || detail.Item.LineHTExactCents != "1250.000" ||
		detail.Item.LineTotalCents != "1250" || len(detail.Events) != 1 || detail.Events[0].EventType != ClaimEventCreated {
		t.Fatalf("detail=%+v", detail)
	}

	page, err := fixture.service.ListClaims(context.Background(), ClaimFilter{Page: 1, Limit: 10})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Claim.ID != claim.ID {
		t.Fatalf("page/error=%+v/%v", page, err)
	}
}

func TestClaimsRepositoryValidatesAdminOrderItemAndUnitsPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	deliveredOrder, kgItem := fixture.createOrder(t, "delivered", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	pieceOrder, pieceItem := fixture.createOrder(t, "piece", fixture.userID, nil, fixture.userID, "DELIVERED", "PIECE", "10.000")
	pendingOrder := fixture.createOrderHeader(t, "pending", fixture.userID, nil, fixture.userID, "PENDING")
	_, otherItem := fixture.createOrder(t, "other", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")

	tests := []struct {
		name    string
		command CreateClaimCommand
		want    error
	}{
		{"inactive Admin", CreateClaimCommand{fixture.inactiveAdminID, deliveredOrder, kgItem, "1", ClaimReasonMissingProduct, nil}, ErrAdminNotAllowed},
		{"non Admin", CreateClaimCommand{fixture.userID, deliveredOrder, kgItem, "1", ClaimReasonMissingProduct, nil}, ErrAdminNotAllowed},
		{"missing Order", CreateClaimCommand{fixture.adminID, 9_999_999, kgItem, "1", ClaimReasonMissingProduct, nil}, ErrOrderNotFound},
		{"non delivered", CreateClaimCommand{fixture.adminID, pendingOrder, kgItem, "1", ClaimReasonMissingProduct, nil}, ErrOrderNotDelivered},
		{"other OrderItem", CreateClaimCommand{fixture.adminID, deliveredOrder, otherItem, "1", ClaimReasonMissingProduct, nil}, ErrOrderItemNotFound},
		{"fractional piece", CreateClaimCommand{fixture.adminID, pieceOrder, pieceItem, "1.500", ClaimReasonMissingProduct, nil}, ErrInvalidQuantity},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := fixture.service.CreateClaim(context.Background(), test.command); !errors.Is(err, test.want) {
				t.Fatalf("error=%v want %v", err, test.want)
			}
		})
	}
	if _, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{fixture.adminID, deliveredOrder, kgItem, "0.125", ClaimReasonWeightProblem, nil}); err != nil {
		t.Fatalf("decimal KG: %v", err)
	}
	if _, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{fixture.adminID, pieceOrder, pieceItem, "2", ClaimReasonMissingProduct, nil}); err != nil {
		t.Fatalf("integer PIECE: %v", err)
	}
}

func TestClaimsRepositoryCapacityStatusesPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "capacity", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	create := func(quantity string) Claim {
		t.Helper()
		claim, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{fixture.adminID, orderID, itemID, quantity, ClaimReasonQualityProblem, nil})
		if err != nil {
			t.Fatal(err)
		}
		return claim
	}
	accepted := create("2")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET status='ACCEPTED',resolved_at=NOW(),resolved_by_admin_user_id=$2 WHERE id=$1`, accepted.ID, fixture.adminID); err != nil {
		t.Fatal(err)
	}
	refused := create("4")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET status='REFUSED',resolved_at=NOW(),resolved_by_admin_user_id=$2 WHERE id=$1`, refused.ID, fixture.adminID); err != nil {
		t.Fatal(err)
	}
	create("3")
	if _, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{fixture.adminID, orderID, itemID, "5.001", ClaimReasonDamagedProduct, nil}); !errors.Is(err, ErrClaimQuantityExceeded) {
		t.Fatalf("over capacity error=%v", err)
	}
	create("5")
	var engaged string
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COALESCE(SUM(claimed_quantity) FILTER (WHERE status IN ('OPEN','ACCEPTED')),0)::text FROM claims WHERE order_item_id=$1`, itemID).Scan(&engaged); err != nil {
		t.Fatal(err)
	}
	if engaged != "10.000" {
		t.Fatalf("engaged=%s", engaged)
	}
}

func TestClaimsRepositorySerializesCapacityOnOneItemPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "concurrent", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	services, closeConnections := fixture.concurrentServices(t, 2)
	defer closeConnections()
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wait sync.WaitGroup
	for _, service := range services {
		wait.Add(1)
		go func(service *Service) {
			defer wait.Done()
			<-start
			_, err := service.CreateClaim(context.Background(), CreateClaimCommand{fixture.adminID, orderID, itemID, "6", ClaimReasonMissingProduct, nil})
			errs <- err
		}(service)
	}
	close(start)
	wait.Wait()
	close(errs)
	var succeeded, exceeded int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrClaimQuantityExceeded):
			exceeded++
		default:
			t.Fatalf("unexpected concurrent error: %v", err)
		}
	}
	if succeeded != 1 || exceeded != 1 {
		t.Fatalf("success/exceeded=%d/%d", succeeded, exceeded)
	}
	var engaged string
	if err := fixture.conn.QueryRow(context.Background(), `SELECT SUM(claimed_quantity)::text FROM claims WHERE order_item_id=$1 AND status IN ('OPEN','ACCEPTED')`, itemID).Scan(&engaged); err != nil {
		t.Fatal(err)
	}
	if engaged != "6.000" {
		t.Fatalf("engaged=%s", engaged)
	}
}

func TestClaimsRepositoryAllowsDifferentItemsAndListsStableProjectionsPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	companyID := fixture.createCompany(t)
	orderID, firstItem := fixture.createOrder(t, "company", fixture.mainUserID, &companyID, fixture.employeeID, "DELIVERED", "KG", "10.000")
	secondItem := fixture.createOrderItem(t, orderID, "company-second", "KG", "10.000")
	services, closeConnections := fixture.concurrentServices(t, 2)
	defer closeConnections()
	start := make(chan struct{})
	errs := make(chan error, 2)
	items := []int64{firstItem, secondItem}
	var wait sync.WaitGroup
	for index, service := range services {
		wait.Add(1)
		go func(service *Service, itemID int64) {
			defer wait.Done()
			<-start
			_, err := service.CreateClaim(context.Background(), CreateClaimCommand{fixture.adminID, orderID, itemID, "1", ClaimReasonWrongProduct, nil})
			errs <- err
		}(service, items[index])
	}
	close(start)
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("different items: %v", err)
		}
	}
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE claims SET created_at='2026-09-15 12:00:00+00' WHERE order_id=$1`, orderID); err != nil {
		t.Fatal(err)
	}

	status := ClaimStatusOpen
	page, err := fixture.service.ListClaims(context.Background(), ClaimFilter{Page: 1, Limit: 1, Status: &status, OrderID: &orderID})
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].CompanyID == nil ||
		*page.Items[0].CompanyID != companyID || page.Items[0].CreatedByUserID != fixture.employeeID ||
		page.Items[0].CustomerUserID != fixture.mainUserID {
		t.Fatalf("page/error=%+v/%v", page, err)
	}
	secondPage, err := fixture.service.ListClaims(context.Background(), ClaimFilter{Page: 2, Limit: 1, Status: &status, OrderID: &orderID})
	if err != nil || len(secondPage.Items) != 1 || secondPage.Items[0].Claim.ID >= page.Items[0].Claim.ID {
		t.Fatalf("stable pages=%+v/%+v error=%v", page, secondPage, err)
	}
	detail, err := fixture.service.GetClaim(context.Background(), page.Items[0].Claim.ID)
	if err != nil || detail.Summary.CompanyID == nil || *detail.Summary.CompanyID != companyID || detail.Summary.CreatedByUserID != fixture.employeeID {
		t.Fatalf("Company detail/error=%+v/%v", detail, err)
	}
}

func TestClaimsRepositoryResolvesClaimsAndMaterializesSpecializedOutcomesPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "decisions", fixture.userID, nil, fixture.userID, "DELIVERED", "PIECE", "10.000")

	creditClaim := fixture.createClaim(t, orderID, itemID, "1.000")
	comment := "  avoir accordé  "
	creditDetail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: creditClaim.ID,
		OutcomeType: ClaimOutcomeCreditNote, DecisionComment: &comment,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResolvedClaim(t, creditDetail, ClaimStatusAccepted, ClaimOutcomeCreditNote, &comment)
	if creditDetail.CreditNote == nil || creditDetail.CreditNote.ClaimOutcomeID != creditDetail.Outcome.ID ||
		creditDetail.CreditNote.InitialAmount.PostgreSQLString() != "135" ||
		creditDetail.CreditNote.RemainingAmount.PostgreSQLString() != "135" ||
		creditDetail.CreditNote.OwnerUserID == nil || *creditDetail.CreditNote.OwnerUserID != fixture.userID {
		t.Fatalf("Credit Note detail=%+v", creditDetail.CreditNote)
	}

	replacementClaim := fixture.createClaim(t, orderID, itemID, "1.000")
	replacementDetail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: replacementClaim.ID, OutcomeType: ClaimOutcomeReplacement,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResolvedClaim(t, replacementDetail, ClaimStatusAccepted, ClaimOutcomeReplacement, nil)

	refusedClaim := fixture.createClaim(t, orderID, itemID, "1.000")
	blank := ""
	refusedDetail, err := fixture.service.RefuseClaim(context.Background(), RefuseClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: refusedClaim.ID, DecisionComment: &blank,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResolvedClaim(t, refusedDetail, ClaimStatusRefused, "", &blank)

	var creditNotes, replacements int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM credit_notes AS note
		JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id WHERE outcome.claim_id=$1`, creditClaim.ID).Scan(&creditNotes); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM replacements AS replacement
		JOIN claim_outcomes AS outcome ON outcome.id=replacement.claim_outcome_id
		WHERE outcome.claim_id=$1`, replacementClaim.ID).Scan(&replacements); err != nil {
		t.Fatal(err)
	}
	if creditNotes != 1 || replacements != 1 || replacementDetail.CreditNote != nil ||
		replacementDetail.Replacement == nil || refusedDetail.CreditNote != nil || refusedDetail.Replacement != nil {
		t.Fatalf("specialized credit notes/replacements=%d/%d", creditNotes, replacements)
	}
}

func TestClaimsRepositoryMaterializesPendingReplacementsFromHistoricalSnapshotsPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	companyID := fixture.createCompany(t)
	tests := []struct {
		name        string
		suffix      string
		customerID  int64
		companyID   *int64
		createdByID int64
		unit        string
		quantity    string
	}{
		{"Individual PIECE", "repl-ind", fixture.userID, nil, fixture.userID, "PIECE", "2.000"},
		{"Company principal KG", "repl-company", fixture.mainUserID, &companyID, fixture.mainUserID, "KG", "1.250"},
		{"Employee-created Company KG", "repl-employee", fixture.mainUserID, &companyID, fixture.employeeID, "KG", "0.125"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			orderID, itemID := fixture.createOrder(t, test.suffix, test.customerID,
				test.companyID, test.createdByID, "DELIVERED", test.unit, "10.000")
			var productID int64
			if err := fixture.conn.QueryRow(context.Background(), `SELECT product_id FROM order_items WHERE id=$1`, itemID).Scan(&productID); err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.conn.Exec(context.Background(), `UPDATE orders SET
				delivery_address='Historical Avenue 7',delivery_postal_code='8000',
				delivery_locality='Zürich',delivery_country='CH' WHERE id=$1`, orderID); err != nil {
				t.Fatal(err)
			}
			claim := fixture.createClaim(t, orderID, itemID, test.quantity)
			var stockBefore string
			if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text FROM stocks WHERE product_id=$1`, productID).Scan(&stockBefore); err != nil {
				t.Fatal(err)
			}
			detail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
				AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeReplacement,
			})
			if err != nil {
				t.Fatal(err)
			}
			assertResolvedClaim(t, detail, ClaimStatusAccepted, ClaimOutcomeReplacement, nil)
			replacement := detail.Replacement
			if replacement == nil || replacement.ProductID == nil || *replacement.ProductID != productID ||
				replacement.ProductReference != fmt.Sprintf("SNAP-%d-%s", fixture.stamp, test.suffix) ||
				replacement.ProductName != "Snapshot "+test.suffix || replacement.ProductUnit != test.unit ||
				replacement.Quantity.PostgreSQLString() != test.quantity || replacement.Status != ReplacementStatusPending ||
				replacement.DeliveryAddress != "Historical Avenue 7" || replacement.DeliveryPostalCode != "8000" ||
				replacement.DeliveryLocality != "Zürich" || replacement.DeliveryCountry != "CH" ||
				replacement.PlannedDeliveryDate != nil || replacement.PreparedByAdminUserID != nil ||
				replacement.PreparedAt != nil || replacement.DeliveredByAdminUserID != nil || replacement.DeliveredAt != nil ||
				len(replacement.Events) != 1 || replacement.Events[0].EventType != ReplacementEventCreated ||
				!replacement.CreatedAt.Equal(*detail.Summary.Claim.ResolvedAt) ||
				!replacement.UpdatedAt.Equal(*detail.Summary.Claim.ResolvedAt) ||
				!replacement.Events[0].CreatedAt.Equal(*detail.Summary.Claim.ResolvedAt) || detail.CreditNote != nil {
				t.Fatalf("Replacement detail=%+v", detail)
			}
			loaded, err := fixture.service.GetClaim(context.Background(), claim.ID)
			if err != nil || loaded.Replacement == nil || loaded.Replacement.ID != replacement.ID || len(loaded.Replacement.Events) != 1 {
				t.Fatalf("loaded Replacement/error=%+v/%v", loaded.Replacement, err)
			}
			var guards, replacementEvents, movements int
			var stockAfter string
			if err := fixture.conn.QueryRow(context.Background(), `SELECT
				(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1 AND product_id=$2),
				(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='CREATED'),
				(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$1),
				(SELECT quantity::text FROM stocks WHERE product_id=$2)`, replacement.ID, productID).
				Scan(&guards, &replacementEvents, &movements, &stockAfter); err != nil {
				t.Fatal(err)
			}
			if guards != 1 || replacementEvents != 1 || movements != 0 || stockAfter != stockBefore {
				t.Fatalf("guard/events/movements/stock=%d/%d/%d/%s→%s", guards, replacementEvents, movements, stockBefore, stockAfter)
			}
			_, deleteErr := fixture.conn.Exec(context.Background(), `DELETE FROM products WHERE id=$1`, productID)
			assertReplacementProductDeletionBlocked(t, deleteErr)
			if _, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
				AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeReplacement,
			}); !errors.Is(err, ErrClaimAlreadyResolved) {
				t.Fatalf("second acceptance error=%v", err)
			}
		})
	}
}

func TestClaimsRepositoryRejectsReplacementAfterProductDeletionPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "replacement-deleted", fixture.userID, nil,
		fixture.userID, "DELIVERED", "KG", "10.000")
	claim := fixture.createClaim(t, orderID, itemID, "1.000")
	var productID int64
	if err := fixture.conn.QueryRow(context.Background(), `SELECT product_id FROM order_items WHERE id=$1`, itemID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM products WHERE id=$1`, productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeReplacement,
	}); !errors.Is(err, ErrReplacementProductUnavailable) {
		t.Fatalf("deleted Product error=%v", err)
	}
	assertClaimTransactionRolledBack(t, fixture, claim.ID, 0)
	var replacements, events, guards int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM replacements AS replacement JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1),
		(SELECT COUNT(*) FROM replacement_events AS event JOIN replacements AS replacement
		 ON replacement.id=event.replacement_id JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1),
		(SELECT COUNT(*) FROM active_replacement_products AS guard JOIN replacements AS replacement
		 ON replacement.id=guard.replacement_id JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1)`, claim.ID).
		Scan(&replacements, &events, &guards); err != nil {
		t.Fatal(err)
	}
	if replacements != 0 || events != 0 || guards != 0 {
		t.Fatalf("rolled back Replacement state=%d/%d/%d", replacements, events, guards)
	}
}

func TestClaimsRepositorySerializesReplacementAcceptanceAgainstProductDeletionPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "replacement-delete-race", fixture.userID, nil,
		fixture.userID, "DELIVERED", "PIECE", "2.000")
	claim := fixture.createClaim(t, orderID, itemID, "1.000")
	var productID int64
	if err := fixture.conn.QueryRow(context.Background(), `SELECT product_id FROM order_items WHERE id=$1`, itemID).Scan(&productID); err != nil {
		t.Fatal(err)
	}

	inserted := make(chan struct{})
	release := make(chan struct{})
	transactions := &pausingReplacementTransactor{repository: NewRepository(fixture.conn), inserted: inserted, release: release}
	service := NewService(transactions, NewRepository(fixture.conn))
	acceptResult := make(chan error, 1)
	go func() {
		_, err := service.AcceptClaim(context.Background(), AcceptClaimCommand{
			AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeReplacement,
		})
		acceptResult <- err
	}()
	<-inserted

	deleteConn, err := database.Connect(fixture.cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteConn.Close(context.Background())
	deleteResult := make(chan error, 1)
	go func() {
		_, err := deleteConn.Exec(context.Background(), `DELETE FROM products WHERE id=$1`, productID)
		deleteResult <- err
	}()
	select {
	case err := <-deleteResult:
		t.Fatalf("Product deletion was not serialized, error=%v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-acceptResult; err != nil {
		t.Fatalf("accept Replacement: %v", err)
	}
	assertReplacementProductDeletionBlocked(t, <-deleteResult)
	var status string
	var replacements, guards int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT status::text,
		(SELECT COUNT(*) FROM replacements AS replacement JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=claim.id),
		(SELECT COUNT(*) FROM active_replacement_products AS guard JOIN replacements AS replacement
		 ON replacement.id=guard.replacement_id JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=claim.id)
		FROM claims AS claim WHERE claim.id=$1`, claim.ID).Scan(&status, &replacements, &guards); err != nil {
		t.Fatal(err)
	}
	if status != "ACCEPTED" || replacements != 1 || guards != 1 {
		t.Fatalf("final status/Replacement/guard=%s/%d/%d", status, replacements, guards)
	}
}

func TestClaimsRepositoryCreditNoteMarginalSplitAndCompanyOwnershipPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	companyID := fixture.createCompany(t)
	principalOrderID, principalItemID := fixture.createOrder(t, "credit-company-principal", fixture.mainUserID, &companyID,
		fixture.mainUserID, "DELIVERED", "PIECE", "1.000")
	principalClaim := fixture.createClaim(t, principalOrderID, principalItemID, "1.000")
	principalDetail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: principalClaim.ID, OutcomeType: ClaimOutcomeCreditNote,
	})
	if err != nil {
		t.Fatal(err)
	}
	if principalDetail.CreditNote == nil || principalDetail.CreditNote.OwnerCompanyID == nil ||
		*principalDetail.CreditNote.OwnerCompanyID != companyID || principalDetail.CreditNote.OwnerUserID != nil {
		t.Fatalf("principal Company Credit Note=%+v", principalDetail.CreditNote)
	}

	orderID, itemID := fixture.createOrder(t, "credit-split", fixture.mainUserID, &companyID,
		fixture.employeeID, "DELIVERED", "KG", "1.000")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items
		SET unit_price_cents=199,vat_rate=8.10,line_ht_exact_cents=199.000,line_total_cents=199
		WHERE id=$1`, itemID); err != nil {
		t.Fatal(err)
	}

	first := fixture.createClaim(t, orderID, itemID, "0.500")
	second := fixture.createClaim(t, orderID, itemID, "0.500")
	firstDetail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: first.ID, OutcomeType: ClaimOutcomeCreditNote,
	})
	if err != nil {
		t.Fatal(err)
	}
	secondDetail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: second.ID, OutcomeType: ClaimOutcomeCreditNote,
	})
	if err != nil {
		t.Fatal(err)
	}
	if firstDetail.CreditNote == nil || secondDetail.CreditNote == nil ||
		firstDetail.CreditNote.InitialAmount.PostgreSQLString() != "108" ||
		secondDetail.CreditNote.InitialAmount.PostgreSQLString() != "107" ||
		firstDetail.CreditNote.OwnerCompanyID == nil || *firstDetail.CreditNote.OwnerCompanyID != companyID ||
		firstDetail.CreditNote.OwnerUserID != nil {
		t.Fatalf("split Credit Notes=%+v/%+v", firstDetail.CreditNote, secondDetail.CreditNote)
	}
	var total string
	if err := fixture.conn.QueryRow(context.Background(), `SELECT SUM(note.initial_amount_cents)::text
		FROM credit_notes AS note JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id
		JOIN claims AS claim ON claim.id=outcome.claim_id WHERE claim.order_item_id=$1`, itemID).Scan(&total); err != nil || total != "215" {
		t.Fatalf("split total=%s err=%v", total, err)
	}
}

func TestClaimsRepositorySerializesConcurrentCreditNoteMarginalsPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "credit-race", fixture.userID, nil, fixture.userID,
		"DELIVERED", "KG", "1.000")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items
		SET unit_price_cents=199,vat_rate=8.10,line_ht_exact_cents=199.000,line_total_cents=199
		WHERE id=$1`, itemID); err != nil {
		t.Fatal(err)
	}
	claims := []Claim{fixture.createClaim(t, orderID, itemID, "0.500"), fixture.createClaim(t, orderID, itemID, "0.500")}
	services, closeConnections := fixture.concurrentServices(t, 2)
	defer closeConnections()
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wait sync.WaitGroup
	for index, service := range services {
		wait.Add(1)
		go func(service *Service, claimID int64) {
			defer wait.Done()
			<-start
			_, err := service.AcceptClaim(context.Background(), AcceptClaimCommand{
				AdminUserID: fixture.adminID, ClaimID: claimID, OutcomeType: ClaimOutcomeCreditNote,
			})
			errs <- err
		}(service, claims[index].ID)
	}
	close(start)
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Credit Note: %v", err)
		}
	}
	var amount107, amount108 int
	var total string
	if err := fixture.conn.QueryRow(context.Background(), `SELECT
		COUNT(*) FILTER (WHERE note.initial_amount_cents=107),
		COUNT(*) FILTER (WHERE note.initial_amount_cents=108),
		SUM(note.initial_amount_cents)::text
		FROM credit_notes AS note JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id
		JOIN claims AS claim ON claim.id=outcome.claim_id WHERE claim.order_item_id=$1`, itemID).
		Scan(&amount107, &amount108, &total); err != nil || amount107 != 1 || amount108 != 1 || total != "215" {
		t.Fatalf("concurrent split=107:%d 108:%d total:%s err=%v", amount107, amount108, total, err)
	}
}

func TestClaimsRepositoryDifferentCreditNoteQuantitiesPreserveTheCumulativeTotalPostgreSQL(t *testing.T) {
	tests := []struct {
		name            string
		quantities      []string
		expectedAmounts []string
	}{
		{name: "small quantity first", quantities: []string{"0.003", "0.030"}, expectedAmounts: []string{"1", "7"}},
		{name: "large quantity first", quantities: []string{"0.030", "0.003"}, expectedAmounts: []string{"6", "2"}},
	}
	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newClaimsPostgreSQLFixture(t)
			orderID, itemID := fixture.createOrder(t, fmt.Sprintf("credit-order-%d", index), fixture.userID, nil,
				fixture.userID, "DELIVERED", "KG", "0.033")
			if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items
				SET unit_price_cents=199,vat_rate=8.10,line_ht_exact_cents=6.567,line_total_cents=7
				WHERE id=$1`, itemID); err != nil {
				t.Fatal(err)
			}

			amounts := make([]string, 0, len(test.quantities))
			for _, quantity := range test.quantities {
				claim := fixture.createClaim(t, orderID, itemID, quantity)
				detail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
					AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeCreditNote,
				})
				if err != nil {
					t.Fatal(err)
				}
				amounts = append(amounts, detail.CreditNote.InitialAmount.PostgreSQLString())
			}
			if amounts[0] != test.expectedAmounts[0] || amounts[1] != test.expectedAmounts[1] {
				t.Fatalf("ordered marginal amounts=%v, want %v", amounts, test.expectedAmounts)
			}
			var total string
			if err := fixture.conn.QueryRow(context.Background(), `SELECT SUM(note.initial_amount_cents)::text
				FROM credit_notes AS note JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id
				JOIN claims AS claim ON claim.id=outcome.claim_id WHERE claim.order_item_id=$1`, itemID).Scan(&total); err != nil || total != "8" {
				t.Fatalf("cumulative Credit Note total=%s err=%v", total, err)
			}
		})
	}
}

func TestClaimsRepositoryCreditNoteAmountTooSmallRollsBackPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "credit-zero", fixture.userID, nil, fixture.userID,
		"DELIVERED", "KG", "0.001")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items
		SET unit_price_cents=1,vat_rate=0,line_ht_exact_cents=0.001,line_total_cents=0 WHERE id=$1`, itemID); err != nil {
		t.Fatal(err)
	}
	claim := fixture.createClaim(t, orderID, itemID, "0.001")
	_, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeCreditNote,
	})
	if !errors.Is(err, ErrCreditNoteAmountTooSmall) {
		t.Fatalf("zero Credit Note error=%v", err)
	}
	assertClaimTransactionRolledBack(t, fixture, claim.ID, 0)
}

func TestClaimsRepositoryDecisionConcurrencyPostgreSQL(t *testing.T) {
	tests := []struct {
		name   string
		first  ClaimOutcomeType
		second ClaimOutcomeType
	}{
		{"accept versus refuse", ClaimOutcomeCreditNote, ""},
		{"credit note versus replacement", ClaimOutcomeCreditNote, ClaimOutcomeReplacement},
		{"identical accept", ClaimOutcomeCreditNote, ClaimOutcomeCreditNote},
		{"identical replacement", ClaimOutcomeReplacement, ClaimOutcomeReplacement},
		{"identical refuse", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newClaimsPostgreSQLFixture(t)
			orderID, itemID := fixture.createOrder(t, "decision-race", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
			claim := fixture.createClaim(t, orderID, itemID, "2.000")
			services, closeConnections := fixture.concurrentServices(t, 2)
			defer closeConnections()
			start := make(chan struct{})
			errs := make(chan error, 2)
			outcomes := []ClaimOutcomeType{test.first, test.second}
			var wait sync.WaitGroup
			for index, service := range services {
				wait.Add(1)
				go func(service *Service, outcomeType ClaimOutcomeType) {
					defer wait.Done()
					<-start
					var err error
					if outcomeType == "" {
						_, err = service.RefuseClaim(context.Background(), RefuseClaimCommand{AdminUserID: fixture.adminID, ClaimID: claim.ID})
					} else {
						_, err = service.AcceptClaim(context.Background(), AcceptClaimCommand{AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: outcomeType})
					}
					errs <- err
				}(service, outcomes[index])
			}
			close(start)
			wait.Wait()
			close(errs)
			var succeeded, alreadyResolved int
			for err := range errs {
				switch {
				case err == nil:
					succeeded++
				case errors.Is(err, ErrClaimAlreadyResolved):
					alreadyResolved++
				default:
					t.Fatalf("unexpected concurrent error: %v", err)
				}
			}
			if succeeded != 1 || alreadyResolved != 1 {
				t.Fatalf("success/already resolved=%d/%d", succeeded, alreadyResolved)
			}
			var terminalEvents, outcomeCount int
			if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_events WHERE claim_id=$1 AND event_type IN ('ACCEPTED','REFUSED')`, claim.ID).Scan(&terminalEvents); err != nil {
				t.Fatal(err)
			}
			if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_outcomes WHERE claim_id=$1`, claim.ID).Scan(&outcomeCount); err != nil {
				t.Fatal(err)
			}
			var status string
			if err := fixture.conn.QueryRow(context.Background(), `SELECT status::text FROM claims WHERE id=$1`, claim.ID).Scan(&status); err != nil {
				t.Fatal(err)
			}
			if terminalEvents != 1 || outcomeCount > 1 || (status == "ACCEPTED") != (outcomeCount == 1) {
				t.Fatalf("status/events/outcomes=%s/%d/%d", status, terminalEvents, outcomeCount)
			}
			if test.first == ClaimOutcomeReplacement && test.second == ClaimOutcomeReplacement {
				var replacements, replacementEvents, guards int
				if err := fixture.conn.QueryRow(context.Background(), `SELECT
					(SELECT COUNT(*) FROM replacements AS replacement JOIN claim_outcomes AS outcome
					 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1),
					(SELECT COUNT(*) FROM replacement_events AS event JOIN replacements AS replacement
					 ON replacement.id=event.replacement_id JOIN claim_outcomes AS outcome
					 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1),
					(SELECT COUNT(*) FROM active_replacement_products AS guard JOIN replacements AS replacement
					 ON replacement.id=guard.replacement_id JOIN claim_outcomes AS outcome
					 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1)`, claim.ID).
					Scan(&replacements, &replacementEvents, &guards); err != nil {
					t.Fatal(err)
				}
				if replacements != 1 || replacementEvents != 1 || guards != 1 {
					t.Fatalf("concurrent Replacement state=%d/%d/%d", replacements, replacementEvents, guards)
				}
			}
		})
	}
}

func TestClaimsRepositoryDecisionCapacityPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	refusedOrder, refusedItem := fixture.createOrder(t, "refused-capacity", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	refused := fixture.createClaim(t, refusedOrder, refusedItem, "10.000")
	if _, err := fixture.service.RefuseClaim(context.Background(), RefuseClaimCommand{AdminUserID: fixture.adminID, ClaimID: refused.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{
		AdminUserID: fixture.adminID, OrderID: refusedOrder, OrderItemID: refusedItem,
		ClaimedQuantity: "10.000", Reason: ClaimReasonMissingProduct,
	}); err != nil {
		t.Fatalf("refused quantity was not released: %v", err)
	}

	acceptedOrder, acceptedItem := fixture.createOrder(t, "accepted-capacity", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	accepted := fixture.createClaim(t, acceptedOrder, acceptedItem, "10.000")
	if _, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: accepted.ID, OutcomeType: ClaimOutcomeCreditNote,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{
		AdminUserID: fixture.adminID, OrderID: acceptedOrder, OrderItemID: acceptedItem,
		ClaimedQuantity: "0.001", Reason: ClaimReasonMissingProduct,
	}); !errors.Is(err, ErrClaimQuantityExceeded) {
		t.Fatalf("accepted quantity error=%v", err)
	}
}

func TestClaimsRepositoryDecisionRollbacksPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "decision-rollback", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")

	outcomeFailure := fixture.createClaim(t, orderID, itemID, "1.000")
	if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO claim_outcomes
		(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'CREDIT_NOTE',$2)`, outcomeFailure.ID, fixture.adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: outcomeFailure.ID, OutcomeType: ClaimOutcomeReplacement,
	}); err == nil {
		t.Fatal("duplicate outcome must fail")
	}
	assertClaimTransactionRolledBack(t, fixture, outcomeFailure.ID, 1)

	if _, err := fixture.conn.Exec(context.Background(), `CREATE FUNCTION reject_terminal_claim_event()
		RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF NEW.event_type IN ('ACCEPTED','REFUSED') THEN RAISE EXCEPTION 'terminal event unavailable'; END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_terminal_claim_event BEFORE INSERT ON claim_events
		FOR EACH ROW EXECUTE FUNCTION reject_terminal_claim_event();`); err != nil {
		t.Fatal(err)
	}
	acceptEventFailure := fixture.createClaim(t, orderID, itemID, "1.000")
	if _, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: acceptEventFailure.ID, OutcomeType: ClaimOutcomeCreditNote,
	}); err == nil {
		t.Fatal("accepted event failure must fail")
	}
	assertClaimTransactionRolledBack(t, fixture, acceptEventFailure.ID, 0)
	refuseEventFailure := fixture.createClaim(t, orderID, itemID, "1.000")
	if _, err := fixture.service.RefuseClaim(context.Background(), RefuseClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: refuseEventFailure.ID,
	}); err == nil {
		t.Fatal("refused event failure must fail")
	}
	assertClaimTransactionRolledBack(t, fixture, refuseEventFailure.ID, 0)
	if _, err := fixture.conn.Exec(context.Background(), `DROP TRIGGER reject_terminal_claim_event ON claim_events;
		DROP FUNCTION reject_terminal_claim_event();`); err != nil {
		t.Fatal(err)
	}

	detailFailure := fixture.createClaim(t, orderID, itemID, "1.000")
	if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO claim_outcomes
		(claim_id,outcome_type,created_by_admin_user_id) VALUES($1,'REPLACEMENT',$2)`, detailFailure.ID, fixture.adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.RefuseClaim(context.Background(), RefuseClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: detailFailure.ID,
	}); err == nil {
		t.Fatal("inconsistent loaded detail must fail")
	}
	assertClaimTransactionRolledBack(t, fixture, detailFailure.ID, 1)
}

func assertClaimTransactionRolledBack(t *testing.T, fixture *claimsPostgreSQLFixture, claimID int64, wantOutcomes int) {
	t.Helper()
	var status string
	var outcomes, terminalEvents int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT status::text FROM claims WHERE id=$1`, claimID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_outcomes WHERE claim_id=$1`, claimID).Scan(&outcomes); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_events WHERE claim_id=$1 AND event_type IN ('ACCEPTED','REFUSED')`, claimID).Scan(&terminalEvents); err != nil {
		t.Fatal(err)
	}
	if status != "OPEN" || outcomes != wantOutcomes || terminalEvents != 0 {
		t.Fatalf("rolled back status/outcomes/events=%s/%d/%d", status, outcomes, terminalEvents)
	}
	var creditNotes int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM credit_notes AS note
		JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id WHERE outcome.claim_id=$1`, claimID).Scan(&creditNotes); err != nil {
		t.Fatal(err)
	}
	if creditNotes != 0 {
		t.Fatalf("rolled back Credit Notes=%d", creditNotes)
	}
	var replacements, replacementEvents, guards int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM replacements AS replacement JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1),
		(SELECT COUNT(*) FROM replacement_events AS event JOIN replacements AS replacement
		 ON replacement.id=event.replacement_id JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1),
		(SELECT COUNT(*) FROM active_replacement_products AS guard JOIN replacements AS replacement
		 ON replacement.id=guard.replacement_id JOIN claim_outcomes AS outcome
		 ON outcome.id=replacement.claim_outcome_id WHERE outcome.claim_id=$1)`, claimID).
		Scan(&replacements, &replacementEvents, &guards); err != nil {
		t.Fatal(err)
	}
	if replacements != 0 || replacementEvents != 0 || guards != 0 {
		t.Fatalf("rolled back Replacements/events/guards=%d/%d/%d", replacements, replacementEvents, guards)
	}
}

func assertReplacementProductDeletionBlocked(t *testing.T, err error) {
	t.Helper()
	var postgresError *pgconn.PgError
	if !errors.As(err, &postgresError) ||
		(postgresError.ConstraintName != "chk_replacement_active_product" &&
			postgresError.ConstraintName != "fk_active_replacement_product_product") {
		t.Fatalf("Product deletion error=%v", err)
	}
}

func assertResolvedClaim(t *testing.T, detail ClaimDetail, status ClaimStatus, outcomeType ClaimOutcomeType, comment *string) {
	t.Helper()
	claim := detail.Summary.Claim
	if claim.Status != status || claim.ResolvedAt == nil || claim.ResolvedByAdminUserID == nil ||
		*claim.ResolvedByAdminUserID <= 0 || !claim.UpdatedAt.Equal(*claim.ResolvedAt) ||
		(comment == nil) != (claim.DecisionComment == nil) {
		t.Fatalf("resolved Claim=%+v", claim)
	}
	if comment != nil && *claim.DecisionComment != *comment {
		t.Fatalf("decision comment=%q want %q", *claim.DecisionComment, *comment)
	}
	if len(detail.Events) != 2 || !detail.Events[1].CreatedAt.Equal(*claim.ResolvedAt) {
		t.Fatalf("events=%+v", detail.Events)
	}
	if status == ClaimStatusAccepted {
		if detail.Outcome == nil || detail.Outcome.OutcomeType != outcomeType ||
			detail.Outcome.ClaimID != claim.ID || !detail.Outcome.CreatedAt.Equal(*claim.ResolvedAt) {
			t.Fatalf("outcome=%+v", detail.Outcome)
		}
	} else if detail.Outcome != nil {
		t.Fatalf("refused outcome=%+v", detail.Outcome)
	}
}

type claimsPostgreSQLFixture struct {
	t               *testing.T
	conn            *pgx.Conn
	cfg             config.Config
	service         *Service
	adminID         int64
	inactiveAdminID int64
	userID          int64
	mainUserID      int64
	employeeID      int64
	stamp           int64
	orderSequence   int
	productSequence int
}

type pausingReplacementTransactor struct {
	repository *PostgreSQLRepository
	inserted   chan struct{}
	release    chan struct{}
}

func (transactor *pausingReplacementTransactor) WithinTransaction(
	ctx context.Context,
	fn func(TransactionStore) error,
) error {
	tx, err := transactor.repository.begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	store := &pausingReplacementStore{
		TransactionStore: &postgresTransactionStore{db: tx},
		inserted:         transactor.inserted,
		release:          transactor.release,
	}
	if err := fn(store); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type pausingReplacementStore struct {
	TransactionStore
	inserted chan struct{}
	release  chan struct{}
}

func (store *pausingReplacementStore) InsertReplacement(
	ctx context.Context,
	record CreateReplacementRecord,
) (Replacement, error) {
	replacement, err := store.TransactionStore.InsertReplacement(ctx, record)
	if err != nil {
		return Replacement{}, err
	}
	close(store.inserted)
	<-store.release
	return replacement, nil
}

func newClaimsPostgreSQLFixture(t *testing.T) *claimsPostgreSQLFixture {
	t.Helper()
	conn, cfg := isolatedClaimsDatabase(t)
	repository := NewRepository(conn)
	fixture := &claimsPostgreSQLFixture{t: t, conn: conn, cfg: cfg, service: NewService(repository, repository), stamp: time.Now().UnixNano()}
	fixture.adminID = fixture.createUser(t, "ADMIN", "INDIVIDUAL", true, "admin")
	fixture.inactiveAdminID = fixture.createUser(t, "ADMIN", "INDIVIDUAL", false, "inactive")
	fixture.userID = fixture.createUser(t, "USER", "INDIVIDUAL", true, "user")
	fixture.mainUserID = fixture.createUser(t, "USER", "COMPANY", true, "main")
	fixture.employeeID = fixture.createUser(t, "EMPLOYEE", "INDIVIDUAL", true, "employee")
	return fixture
}

func (fixture *claimsPostgreSQLFixture) createUser(t *testing.T, role, customerType string, active bool, suffix string) int64 {
	t.Helper()
	var id int64
	err := fixture.conn.QueryRow(context.Background(), `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role,active,customer_number)
        VALUES($1,'hash','Claims',$2,$3,$4,$5,$6) RETURNING id`,
		fmt.Sprintf("claims-%s-%d@example.invalid", suffix, fixture.stamp), suffix, customerType, role, active,
		fmt.Sprintf("C-%s-%d", suffix, fixture.stamp)).Scan(&id)
	if err != nil {
		t.Fatalf("create %s: %v", suffix, err)
	}
	return id
}

func (fixture *claimsPostgreSQLFixture) createCompany(t *testing.T) int64 {
	t.Helper()
	var id int64
	err := fixture.conn.QueryRow(context.Background(), `INSERT INTO companies
		(company_name,address,postal_code,locality,country,email,main_account_user_id)
		VALUES($1,'Street','1000','City','CH',$2,$3) RETURNING id`,
		fmt.Sprintf("Claims Company %d", fixture.stamp), fmt.Sprintf("company-%d@example.invalid", fixture.stamp), fixture.mainUserID).Scan(&id)
	if err != nil {
		t.Fatalf("create Company: %v", err)
	}
	return id
}

func (fixture *claimsPostgreSQLFixture) createClaim(t *testing.T, orderID, itemID int64, quantity string) Claim {
	t.Helper()
	claim, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{
		AdminUserID: fixture.adminID, OrderID: orderID, OrderItemID: itemID,
		ClaimedQuantity: quantity, Reason: ClaimReasonQualityProblem,
	})
	if err != nil {
		t.Fatal(err)
	}
	return claim
}

func (fixture *claimsPostgreSQLFixture) createOrder(
	t *testing.T,
	suffix string,
	customerID int64,
	companyID *int64,
	createdByID int64,
	status, unit, quantity string,
) (int64, int64) {
	t.Helper()
	orderID := fixture.createOrderHeader(t, suffix, customerID, companyID, createdByID, status)
	return orderID, fixture.createOrderItem(t, orderID, suffix, unit, quantity)
}

func (fixture *claimsPostgreSQLFixture) createOrderHeader(
	t *testing.T,
	suffix string,
	customerID int64,
	companyID *int64,
	createdByID int64,
	status string,
) int64 {
	t.Helper()
	fixture.orderSequence++
	var orderID int64
	err := fixture.conn.QueryRow(context.Background(), `INSERT INTO orders
        (order_number,customer_user_id,company_id,created_by_user_id,status,payment_mode,payment_status,
         planned_delivery_date,customer_number,customer_name,customer_email,customer_phone,
         delivery_address,delivery_postal_code,delivery_locality,delivery_country,
         idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,
         total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents)
        VALUES($1,$2,$3,$4,$5,'INVOICE','PENDING',CURRENT_DATE,$6,$7,$8,'0210000000',
               'Street','1000','City','CH',$9,$10,1250.000,1250,101,1351,'CENT','CENT',0)
		RETURNING id`, fmt.Sprintf("FS-20260915-%06d", fixture.orderSequence), customerID, companyID, createdByID,
		status, fmt.Sprintf("CUSTOMER-%s", suffix), "Customer "+suffix,
		fmt.Sprintf("%s-%d@example.invalid", suffix, fixture.stamp), fmt.Sprintf("claim-%d-%s", fixture.stamp, suffix), make([]byte, 32)).Scan(&orderID)
	if err != nil {
		t.Fatalf("create Order %s: %v", suffix, err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO invoices
		(invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
		 total_ht_cents,total_vat_cents,total_ttc_cents,total_ttc_rounding_policy,cash_rounding_cents,
		 seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,
		 document_policy)
		SELECT $1,$2,'Claims Customer','Street','1000','City','CH',1250,101,1351,'CENT',0,
		       legal_name,address,postal_code,locality,country,email,phone,'STANDARD_V1'
		FROM seller_settings WHERE id=1`, fmt.Sprintf("INV-20990101-%06d", fixture.orderSequence), orderID); err != nil {
		t.Fatalf("create Invoice %s: %v", suffix, err)
	}
	return orderID
}

func (fixture *claimsPostgreSQLFixture) createOrderItem(t *testing.T, orderID int64, suffix, unit, quantity string) int64 {
	t.Helper()
	productID := fixture.createProduct(t, unit)
	var itemID int64
	err := fixture.conn.QueryRow(context.Background(), `INSERT INTO order_items
        (order_id,product_id,product_reference,product_name,product_detail,product_origin,quantity,
         unit_price_cents,line_total_cents,product_unit,vat_rate,line_ht_exact_cents)
		VALUES($1,$2,$3,$4,'Historical detail','CH',$5,125,ROUND($5::NUMERIC * 125, 0),$6,8.10,$5::NUMERIC * 125)
		RETURNING id`, orderID, productID, fmt.Sprintf("SNAP-%d-%s", fixture.stamp, suffix), "Snapshot "+suffix, quantity, unit).Scan(&itemID)
	if err != nil {
		t.Fatalf("create OrderItem %s: %v", suffix, err)
	}
	return itemID
}

func (fixture *claimsPostgreSQLFixture) createProduct(t *testing.T, unit string) int64 {
	t.Helper()
	fixture.productSequence++
	suffix := fmt.Sprintf("%d-%d", fixture.stamp, fixture.productSequence)
	var categoryID, subcategoryID, taxID, productID int64
	if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO categories(name,customer_type)
		VALUES($1,'INDIVIDUAL') RETURNING id`, "Claims category "+suffix).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO subcategories(category_id,name,customer_type)
		VALUES($1,$2,'INDIVIDUAL') RETURNING id`, categoryID, "Claims subcategory "+suffix).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `SELECT id FROM tax_categories WHERE rate=8.10 ORDER BY id LIMIT 1`).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.conn.QueryRow(context.Background(), `INSERT INTO products
		(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock)
		VALUES($1,$2,$3,$4,125,$5,$6,0) RETURNING id`, "CLAIM-"+suffix, "Claims product "+suffix,
		categoryID, subcategoryID, unit, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO stocks(product_id,quantity) VALUES($1,100.000)`, productID); err != nil {
		t.Fatal(err)
	}
	return productID
}

func (fixture *claimsPostgreSQLFixture) concurrentServices(t *testing.T, count int) ([]*Service, func()) {
	t.Helper()
	connections := make([]*pgx.Conn, 0, count)
	services := make([]*Service, 0, count)
	for range count {
		conn, err := database.Connect(fixture.cfg)
		if err != nil {
			t.Fatalf("connect concurrent Claim transaction: %v", err)
		}
		connections = append(connections, conn)
		repository := NewRepository(conn)
		services = append(services, NewService(repository, repository))
	}
	return services, func() {
		for _, conn := range connections {
			_ = conn.Close(context.Background())
		}
	}
}

func isolatedClaimsDatabase(t *testing.T) (*pgx.Conn, config.Config) {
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
	databaseName := fmt.Sprintf("foodshop_claims_repository_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{databaseName}.Sanitize()
	if _, err = adminConn.Exec(context.Background(), "CREATE DATABASE "+identifier+" TEMPLATE template0"); err != nil {
		_ = adminConn.Close(context.Background())
		t.Fatalf("create isolated database: %v", err)
	}
	cfg.DBName = databaseName
	conn, err := database.Connect(cfg)
	if err != nil {
		_, _ = adminConn.Exec(context.Background(), "DROP DATABASE "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(context.Background())
		t.Fatalf("connect isolated database: %v", err)
	}
	if err := migrations.NewRunner(conn, "../../migrations").Run(); err != nil {
		_ = conn.Close(context.Background())
		_, _ = adminConn.Exec(context.Background(), "DROP DATABASE "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(context.Background())
		t.Fatalf("migrate isolated database through 067: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = conn.Close(ctx)
		_, _ = adminConn.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(ctx)
	})
	return conn, cfg
}
