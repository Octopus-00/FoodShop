package claims

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/invoices"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/orders"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
)

// Cette suite opt-in utilise une base PostgreSQL isolée et migrée pour vérifier les vrais verrous
// Claim/OrderItem/Stock, les rollbacks et l'absence d'état partiel sous concurrence.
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

func TestClaimsCreditNoteUsesPackageV2SnapshotPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	orderID, itemID := fixture.createOrder(t, "package-v2-credit", fixture.userID, nil, fixture.userID, "DELIVERED", "KG", "10.000")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE order_items
		SET pricing_model='PACKAGE_V2',package_weight_kg=1.500,line_ht_exact_cents=1875.000,line_total_cents=1875
		WHERE id=$1`, itemID); err != nil {
		t.Fatal(err)
	}
	claim, err := fixture.service.CreateClaim(context.Background(), CreateClaimCommand{
		AdminUserID: fixture.adminID, OrderID: orderID, OrderItemID: itemID,
		ClaimedQuantity: "2", Reason: ClaimReasonQualityProblem,
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeCreditNote,
	})
	if err != nil {
		t.Fatal(err)
	}
	if detail.CreditNote == nil || detail.CreditNote.InitialAmount.PostgreSQLString() != "405" ||
		detail.CreditNote.RemainingAmount.PostgreSQLString() != "405" {
		t.Fatalf("PACKAGE_V2 Credit Note=%+v", detail.CreditNote)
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
	orderNumber := page.Items[0].OrderNumber
	byNumber, err := fixture.service.ListClaims(context.Background(), ClaimFilter{Page: 1, Limit: 10, Status: &status, OrderNumber: &orderNumber})
	if err != nil || byNumber.Total != 2 || len(byNumber.Items) != 2 {
		t.Fatalf("order number page/error=%+v/%v", byNumber, err)
	}
	missingOrderNumber := "FS-20991231-NONE00"
	missing, err := fixture.service.ListClaims(context.Background(), ClaimFilter{Page: 1, Limit: 10, OrderNumber: &missingOrderNumber})
	if err != nil || missing.Total != 0 || len(missing.Items) != 0 {
		t.Fatalf("missing order number page/error=%+v/%v", missing, err)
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

func TestClaimsRepositoryPreparesReplacementsAndConsumesStockPostgreSQL(t *testing.T) {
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
		stock       string
	}{
		{"Individual PIECE exact stock", "prepare-individual", fixture.userID, nil, fixture.userID, "PIECE", "2.000", "2.000"},
		{"Company principal KG", "prepare-company", fixture.mainUserID, &companyID, fixture.mainUserID, "KG", "1.250", "5.000"},
		{"Employee-created Company KG", "prepare-employee", fixture.mainUserID, &companyID, fixture.employeeID, "KG", "0.125", "1.000"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, replacement, productID := fixture.createPendingReplacement(t, test.suffix, test.customerID,
				test.companyID, test.createdByID, test.unit, test.quantity)
			if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=$2::numeric WHERE product_id=$1`, productID, test.stock); err != nil {
				t.Fatal(err)
			}

			detail, err := fixture.service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
				AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
			})
			if err != nil {
				t.Fatal(err)
			}
			prepared := detail.Replacement
			if prepared == nil || prepared.ID != replacement.ID || prepared.Status != ReplacementStatusPrepared ||
				prepared.PlannedDeliveryDate == nil || prepared.PreparedByAdminUserID == nil ||
				*prepared.PreparedByAdminUserID != fixture.adminID || prepared.PreparedAt == nil ||
				prepared.DeliveredByAdminUserID != nil || prepared.DeliveredAt != nil || len(prepared.Events) != 2 ||
				prepared.Events[1].EventType != ReplacementEventPrepared ||
				!prepared.Events[1].CreatedAt.Equal(*prepared.PreparedAt) || !prepared.UpdatedAt.Equal(*prepared.PreparedAt) {
				t.Fatalf("prepared Replacement=%+v", prepared)
			}

			var expectedDate time.Time
			if test.companyID == nil {
				expectedDate, err = orders.CalculateIndividualDeliveryDate(*prepared.PreparedAt)
			} else {
				configuration, loadErr := orders.LoadDeliveryConfiguration(context.Background(), fixture.conn, *prepared.PreparedAt)
				if loadErr != nil {
					t.Fatal(loadErr)
				}
				expectedDate, err = orders.CalculateCompanyDeliveryDate(*prepared.PreparedAt, configuration)
			}
			if err != nil || prepared.PlannedDeliveryDate.Format("2006-01-02") != expectedDate.Format("2006-01-02") {
				t.Fatalf("planned date=%v expected=%v error=%v", prepared.PlannedDeliveryDate, expectedDate, err)
			}

			var stockAfter, movementQuantity, quantityBefore, quantityAfter, reference, name, movementType string
			var actor, movementReplacementID int64
			var orderItemID *int64
			var movementAt time.Time
			if err := fixture.conn.QueryRow(context.Background(), `SELECT stock.quantity::text,
				movement.movement_type::text,movement.quantity::text,movement.quantity_before::text,
				movement.quantity_after::text,movement.product_reference,movement.product_name,
				movement.created_by,movement.created_at,movement.order_item_id,movement.replacement_id
				FROM stocks AS stock JOIN stock_movements AS movement ON movement.product_id=stock.product_id
				WHERE stock.product_id=$1 AND movement.replacement_id=$2`, productID, replacement.ID).
				Scan(&stockAfter, &movementType, &movementQuantity, &quantityBefore, &quantityAfter,
					&reference, &name, &actor, &movementAt, &orderItemID, &movementReplacementID); err != nil {
				t.Fatal(err)
			}
			if movementType != "REPLACEMENT" || movementQuantity != test.quantity || quantityBefore != test.stock ||
				quantityAfter != stockAfter || reference != replacement.ProductReference || name != replacement.ProductName ||
				actor != fixture.adminID || !movementAt.Equal(*prepared.PreparedAt) || orderItemID != nil ||
				movementReplacementID != replacement.ID {
				t.Fatalf("movement=%s quantity=%s %s→%s stock=%s snapshots=%s/%s actor=%d at=%s orderItem=%v replacement=%d",
					movementType, movementQuantity, quantityBefore, quantityAfter, stockAfter, reference, name,
					actor, movementAt, orderItemID, movementReplacementID)
			}
			var guards, preparedEvents int
			if err := fixture.conn.QueryRow(context.Background(), `SELECT
				(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1 AND product_id=$2),
				(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='PREPARED')`,
				replacement.ID, productID).Scan(&guards, &preparedEvents); err != nil {
				t.Fatal(err)
			}
			if guards != 1 || preparedEvents != 1 {
				t.Fatalf("guard/prepared events=%d/%d", guards, preparedEvents)
			}
		})
	}
}

func TestPrepareReplacementUsesSharedCompanyCutoffAndExceptionsPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE store_settings
		SET timezone='Europe/Zurich',company_order_cutoff='10:00:00';
		UPDATE delivery_days SET active=day_of_week IN (2,4);
		DELETE FROM delivery_date_exceptions;`); err != nil {
		t.Fatal(err)
	}
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		now       time.Time
		exception bool
		want      string
	}{
		{"before cutoff", time.Date(2026, 9, 7, 9, 59, 59, 999999000, location), false, "2026-09-08"},
		{"exactly cutoff", time.Date(2026, 9, 7, 10, 0, 0, 0, location), false, "2026-09-10"},
		{"exception precedence", time.Date(2026, 9, 7, 9, 0, 0, 0, location), true, "2026-09-09"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM delivery_date_exceptions`); err != nil {
				t.Fatal(err)
			}
			if test.exception {
				if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO delivery_date_exceptions
					(exception_date,available,reason) VALUES ('2026-09-08',FALSE,'closed'),('2026-09-09',TRUE,'open')`); err != nil {
					t.Fatal(err)
				}
			}
			configuration, err := orders.LoadDeliveryConfiguration(context.Background(), fixture.conn, test.now)
			if err != nil {
				t.Fatal(err)
			}
			store := validPreparationStore(t)
			companyID := int64(42)
			store.lockedReplacement.CompanyID = &companyID
			store.currentTime = test.now
			store.deliveryConfiguration = configuration
			createdAt := test.now.Add(-time.Hour)
			store.detail.Outcome.CreatedAt = createdAt
			store.detail.Replacement.CreatedAt = createdAt
			store.detail.Replacement.UpdatedAt = createdAt
			store.detail.Replacement.Events[0].CreatedAt = createdAt
			planned, err := orders.CalculateCompanyDeliveryDate(test.now, configuration)
			if err != nil {
				t.Fatal(err)
			}
			setPreparedDetail(t, store, planned)
			if _, err := NewService(&transactionDouble{store: store}, &readerDouble{}).PrepareReplacement(
				context.Background(), PrepareReplacementCommand{AdminUserID: 1, ReplacementID: store.lockedReplacement.ID}); err != nil {
				t.Fatal(err)
			}
			if store.prepareRecord.PlannedDeliveryDate.Format("2006-01-02") != test.want ||
				strings.Join(store.operations, ",") != "admin,lock-replacement,time,delivery,stock,prepare,replacement-event,detail" {
				t.Fatalf("date/operations=%s/%v", store.prepareRecord.PlannedDeliveryDate, store.operations)
			}
		})
	}
}

func TestClaimsRepositoryPreparationStockFailuresRollBackPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	insufficientStock := "1.999"
	for _, test := range []struct {
		name        string
		stock       *string
		wantPresent bool
	}{
		{"insufficient", &insufficientStock, true},
		{"missing", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			claim, replacement, productID := fixture.createPendingReplacement(t, "stock-"+test.name,
				fixture.userID, nil, fixture.userID, "PIECE", "2.000")
			if test.stock == nil {
				if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM stocks WHERE product_id=$1`, productID); err != nil {
					t.Fatal(err)
				}
			} else if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=$2::numeric WHERE product_id=$1`, productID, *test.stock); err != nil {
				t.Fatal(err)
			}
			_, err := fixture.service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
				AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
			})
			if !errors.Is(err, ErrReplacementInsufficientStock) {
				t.Fatalf("error=%v", err)
			}
			fixture.assertPendingReplacement(t, claim.ID, replacement.ID, productID, test.stock, test.wantPresent)
		})
	}
}

func TestClaimsRepositoryRejectsUnauthorizedMissingAndTerminalReplacementPreparationPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	_, replacement, productID := fixture.createPendingReplacement(t, "prepare-errors",
		fixture.userID, nil, fixture.userID, "PIECE", "1.000")
	for _, test := range []struct {
		name    string
		command PrepareReplacementCommand
		want    error
	}{
		{"inactive Admin", PrepareReplacementCommand{fixture.inactiveAdminID, replacement.ID}, ErrAdminNotAllowed},
		{"non Admin", PrepareReplacementCommand{fixture.userID, replacement.ID}, ErrAdminNotAllowed},
		{"missing Replacement", PrepareReplacementCommand{fixture.adminID, 9_999_999}, ErrReplacementNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := fixture.service.PrepareReplacement(context.Background(), test.command); !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
		})
	}
	if _, err := fixture.service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
		AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
		AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
	}); !errors.Is(err, ErrInvalidReplacementTransition) {
		t.Fatalf("second preparation error=%v", err)
	}
	var stock string
	var movements, preparedEvents int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text,
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$2),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$2 AND event_type='PREPARED')
		FROM stocks WHERE product_id=$1`, productID, replacement.ID).Scan(&stock, &movements, &preparedEvents); err != nil {
		t.Fatal(err)
	}
	if stock != "99.000" || movements != 1 || preparedEvents != 1 {
		t.Fatalf("stock/movements/events=%s/%d/%d", stock, movements, preparedEvents)
	}
}

func TestClaimsRepositoryRollsBackPreparationAfterStockConsumptionPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	claim, replacement, productID := fixture.createPendingReplacement(t, "prepare-rollback",
		fixture.userID, nil, fixture.userID, "KG", "1.250")
	stock := "5.000"
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=$2::numeric WHERE product_id=$1`, productID, stock); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `CREATE FUNCTION reject_prepared_replacement_event() RETURNS trigger
		LANGUAGE plpgsql AS $$ BEGIN IF NEW.event_type='PREPARED' THEN RAISE EXCEPTION 'reject prepared event'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER reject_prepared_replacement_event BEFORE INSERT ON replacement_events
		FOR EACH ROW EXECUTE FUNCTION reject_prepared_replacement_event();`); err != nil {
		t.Fatal(err)
	}

	if _, err := fixture.service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
		AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
	}); err == nil {
		t.Fatal("expected prepared event failure")
	}
	fixture.assertPendingReplacement(t, claim.ID, replacement.ID, productID, &stock, true)
}

func TestClaimsRepositorySerializesPreparationOfTheSameReplacementPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	_, replacement, productID := fixture.createPendingReplacement(t, "prepare-same",
		fixture.userID, nil, fixture.userID, "PIECE", "2.000")
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=5 WHERE product_id=$1`, productID); err != nil {
		t.Fatal(err)
	}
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
			_, err := service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
				AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
			})
			errs <- err
		}(service)
	}
	close(start)
	wait.Wait()
	close(errs)
	var succeeded, terminal int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrInvalidReplacementTransition):
			terminal++
		default:
			t.Fatalf("unexpected concurrent error: %v", err)
		}
	}
	var stock string
	var movements, preparedEvents int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text,
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$2),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$2 AND event_type='PREPARED')
		FROM stocks WHERE product_id=$1`, productID, replacement.ID).Scan(&stock, &movements, &preparedEvents); err != nil {
		t.Fatal(err)
	}
	if succeeded != 1 || terminal != 1 || stock != "3.000" || movements != 1 || preparedEvents != 1 {
		t.Fatalf("success/terminal/stock/movements/events=%d/%d/%s/%d/%d", succeeded, terminal, stock, movements, preparedEvents)
	}
}

func TestClaimsRepositorySerializesTwoReplacementsForTheSameProductPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	_, first, productID := fixture.createPendingReplacement(t, "prepare-product-first",
		fixture.userID, nil, fixture.userID, "KG", "1.000")
	secondOrder := fixture.createOrderHeader(t, "prepare-product-second", fixture.userID, nil, fixture.userID, "DELIVERED")
	secondItem := fixture.createOrderItemForProduct(t, secondOrder, productID, "prepare-product-second", "KG", "10.000")
	secondClaim := fixture.createClaim(t, secondOrder, secondItem, "1.000")
	secondDetail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: secondClaim.ID, OutcomeType: ClaimOutcomeReplacement,
	})
	if err != nil || secondDetail.Replacement == nil {
		t.Fatalf("second Replacement/error=%+v/%v", secondDetail.Replacement, err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=1 WHERE product_id=$1`, productID); err != nil {
		t.Fatal(err)
	}

	services, closeConnections := fixture.concurrentServices(t, 2)
	defer closeConnections()
	start := make(chan struct{})
	type result struct {
		id  int64
		err error
	}
	results := make(chan result, 2)
	var wait sync.WaitGroup
	for index, replacementID := range []int64{first.ID, secondDetail.Replacement.ID} {
		wait.Add(1)
		go func(service *Service, id int64) {
			defer wait.Done()
			<-start
			_, err := service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
				AdminUserID: fixture.adminID, ReplacementID: id,
			})
			results <- result{id: id, err: err}
		}(services[index], replacementID)
	}
	close(start)
	wait.Wait()
	close(results)
	var succeeded, insufficient int
	for result := range results {
		switch {
		case result.err == nil:
			succeeded++
		case errors.Is(result.err, ErrReplacementInsufficientStock):
			insufficient++
		default:
			t.Fatalf("Replacement %d error=%v", result.id, result.err)
		}
	}
	var stock string
	var prepared, pending, movements int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text,
		(SELECT COUNT(*) FROM replacements WHERE id=ANY($2) AND status='PREPARED'),
		(SELECT COUNT(*) FROM replacements WHERE id=ANY($2) AND status='PENDING'),
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=ANY($2))
		FROM stocks WHERE product_id=$1`, productID, []int64{first.ID, secondDetail.Replacement.ID}).
		Scan(&stock, &prepared, &pending, &movements); err != nil {
		t.Fatal(err)
	}
	if succeeded != 1 || insufficient != 1 || stock != "0.000" || prepared != 1 || pending != 1 || movements != 1 {
		t.Fatalf("success/insufficient/stock/prepared/pending/movements=%d/%d/%s/%d/%d/%d",
			succeeded, insufficient, stock, prepared, pending, movements)
	}
}

func TestClaimsRepositorySerializesReplacementPreparationAgainstOrderValidationPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	_, replacement, productID := fixture.createPendingReplacement(t, "prepare-vs-order",
		fixture.userID, nil, fixture.userID, "PIECE", "1.000")
	pendingOrder := fixture.createOrderHeader(t, "validation-vs-prepare", fixture.userID, nil, fixture.userID, "PENDING")
	if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM invoices WHERE order_id=$1`, pendingOrder); err != nil {
		t.Fatal(err)
	}
	fixture.createOrderItemForProduct(t, pendingOrder, productID, "validation-vs-prepare", "PIECE", "1.000")
	if _, err := fixture.conn.Exec(context.Background(), `INSERT INTO catalog_product_publications
		(product_id,customer_type,category_id,subcategory_id,price_cents,active)
		SELECT id,'INDIVIDUAL',category_id,subcategory_id,4000,TRUE FROM products WHERE id=$1
		ON CONFLICT(product_id,customer_type) DO UPDATE SET price_cents=EXCLUDED.price_cents,active=TRUE`, productID); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=1 WHERE product_id=$1`, productID); err != nil {
		t.Fatal(err)
	}

	prepareRepository := NewRepository(fixture.conn)
	prepareService := NewService(prepareRepository, prepareRepository)
	validationConn, err := database.Connect(fixture.cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer validationConn.Close(context.Background())
	validation := orders.NewAdminOrderValidationService(orders.NewTransactor(validationConn),
		invoices.NewIssuer(invoices.NewNumberGenerator(), nil))
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		<-start
		_, err := prepareService.PrepareReplacement(context.Background(), PrepareReplacementCommand{
			AdminUserID: fixture.adminID, ReplacementID: replacement.ID,
		})
		errs <- err
	}()
	go func() {
		defer wait.Done()
		<-start
		errs <- validation.ValidateOrder(context.Background(), fixture.adminID, pendingOrder)
	}()
	close(start)
	wait.Wait()
	close(errs)
	var succeeded, insufficient int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrReplacementInsufficientStock), errors.Is(err, orders.ErrInsufficientStock):
			insufficient++
		default:
			t.Fatalf("unexpected prepare/validation error: %v", err)
		}
	}
	var stock string
	var movements int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text,
		(SELECT COUNT(*) FROM stock_movements WHERE product_id=$1) FROM stocks WHERE product_id=$1`, productID).
		Scan(&stock, &movements); err != nil {
		t.Fatal(err)
	}
	if succeeded != 1 || insufficient != 1 || stock != "0.000" || movements != 1 {
		t.Fatalf("success/insufficient/stock/movements=%d/%d/%s/%d", succeeded, insufficient, stock, movements)
	}
}

func TestClaimsRepositoryDeliversReplacementWithoutChangingStockAndPreservesSnapshotsPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	claim, prepared, productID := fixture.createPreparedReplacement(t, "deliver-success",
		fixture.userID, nil, fixture.userID, "KG", "1.250", "5.000")
	if prepared.PlannedDeliveryDate == nil || prepared.PreparedByAdminUserID == nil || prepared.PreparedAt == nil {
		t.Fatalf("prepared Replacement=%+v", prepared)
	}
	stockBefore, movementBefore := fixture.replacementStockState(t, productID, prepared.ID)
	plannedBefore, preparedAdminBefore, preparedAtBefore := *prepared.PlannedDeliveryDate,
		*prepared.PreparedByAdminUserID, *prepared.PreparedAt

	detail, err := fixture.service.DeliverReplacement(context.Background(), DeliverReplacementCommand{
		AdminUserID: fixture.adminID, ReplacementID: prepared.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	delivered := detail.Replacement
	if delivered == nil || delivered.Status != ReplacementStatusDelivered || delivered.PlannedDeliveryDate == nil ||
		delivered.PlannedDeliveryDate.Format("2006-01-02") != plannedBefore.Format("2006-01-02") ||
		delivered.PreparedByAdminUserID == nil || *delivered.PreparedByAdminUserID != preparedAdminBefore ||
		delivered.PreparedAt == nil || !delivered.PreparedAt.Equal(preparedAtBefore) ||
		delivered.DeliveredByAdminUserID == nil || *delivered.DeliveredByAdminUserID != fixture.adminID ||
		delivered.DeliveredAt == nil || !delivered.UpdatedAt.Equal(*delivered.DeliveredAt) ||
		len(delivered.Events) != 3 || delivered.Events[2].EventType != ReplacementEventDelivered ||
		!delivered.Events[2].CreatedAt.Equal(*delivered.DeliveredAt) || detail.CreditNote != nil {
		t.Fatalf("delivered Replacement=%+v", delivered)
	}
	stockAfter, movementAfter := fixture.replacementStockState(t, productID, prepared.ID)
	var guard, deliveredEvents int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='DELIVERED')`,
		prepared.ID).Scan(&guard, &deliveredEvents); err != nil {
		t.Fatal(err)
	}
	if stockAfter != stockBefore || movementAfter != movementBefore || guard != 0 || deliveredEvents != 1 {
		t.Fatalf("stock/movements/guard/events=%s→%s/%d→%d/%d/%d",
			stockBefore, stockAfter, movementBefore, movementAfter, guard, deliveredEvents)
	}

	if _, err := fixture.service.DeliverReplacement(context.Background(), DeliverReplacementCommand{
		AdminUserID: fixture.adminID, ReplacementID: prepared.ID,
	}); !errors.Is(err, ErrInvalidReplacementTransition) {
		t.Fatalf("repeated delivery error=%v", err)
	}
	if _, err := fixture.conn.Exec(context.Background(), `DELETE FROM products WHERE id=$1`, productID); err != nil {
		t.Fatalf("delete delivered Replacement Product: %v", err)
	}
	loaded, err := fixture.service.GetClaim(context.Background(), claim.ID)
	if err != nil || loaded.Replacement == nil || loaded.Replacement.ProductID != nil ||
		loaded.Replacement.ProductReference != prepared.ProductReference ||
		loaded.Replacement.ProductName != prepared.ProductName || loaded.Replacement.ProductUnit != prepared.ProductUnit ||
		loaded.Replacement.Quantity.PostgreSQLString() != prepared.Quantity.PostgreSQLString() ||
		loaded.Replacement.DeliveryAddress != prepared.DeliveryAddress ||
		loaded.Replacement.DeliveryPostalCode != prepared.DeliveryPostalCode ||
		loaded.Replacement.DeliveryLocality != prepared.DeliveryLocality ||
		loaded.Replacement.DeliveryCountry != prepared.DeliveryCountry {
		t.Fatalf("historical Replacement/error=%+v/%v", loaded.Replacement, err)
	}
}

func TestClaimsRepositoryRejectsPendingAndUnauthorizedReplacementDeliveryPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	_, pending, productID := fixture.createPendingReplacement(t, "deliver-pending",
		fixture.userID, nil, fixture.userID, "PIECE", "1.000")
	for _, test := range []struct {
		name    string
		command DeliverReplacementCommand
		want    error
	}{
		{"inactive Admin", DeliverReplacementCommand{fixture.inactiveAdminID, pending.ID}, ErrAdminNotAllowed},
		{"non Admin", DeliverReplacementCommand{fixture.userID, pending.ID}, ErrAdminNotAllowed},
		{"missing Replacement", DeliverReplacementCommand{fixture.adminID, 9_999_999}, ErrReplacementNotFound},
		{"pending Replacement", DeliverReplacementCommand{fixture.adminID, pending.ID}, ErrInvalidReplacementTransition},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := fixture.service.DeliverReplacement(context.Background(), test.command); !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
		})
	}
	var status string
	var planned *time.Time
	var movements, deliveredEvents, guards int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT replacement.status::text,replacement.planned_delivery_date,
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=replacement.id),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=replacement.id AND event_type='DELIVERED'),
		(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=replacement.id)
		FROM replacements AS replacement WHERE replacement.id=$1`, pending.ID).
		Scan(&status, &planned, &movements, &deliveredEvents, &guards); err != nil {
		t.Fatal(err)
	}
	var stock string
	if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text FROM stocks WHERE product_id=$1`, productID).Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if status != "PENDING" || planned != nil || movements != 0 || deliveredEvents != 0 || guards != 1 || stock != "100.000" {
		t.Fatalf("status/date/movements/events/guard/stock=%s/%v/%d/%d/%d/%s",
			status, planned, movements, deliveredEvents, guards, stock)
	}
}

func TestClaimsRepositoryRollsBackReplacementDeliveryAndProductGuardPostgreSQL(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*testing.T, *claimsPostgreSQLFixture) *Service
	}{
		{"Update", func(t *testing.T, fixture *claimsPostgreSQLFixture) *Service {
			if _, err := fixture.conn.Exec(context.Background(), `CREATE FUNCTION reject_delivered_replacement_update() RETURNS trigger
				LANGUAGE plpgsql AS $$ BEGIN IF NEW.status='DELIVERED' THEN RAISE EXCEPTION 'reject delivered update'; END IF; RETURN NEW; END $$;
				CREATE TRIGGER reject_delivered_replacement_update BEFORE UPDATE ON replacements
				FOR EACH ROW EXECUTE FUNCTION reject_delivered_replacement_update();`); err != nil {
				t.Fatal(err)
			}
			return fixture.service
		}},
		{"Event", func(t *testing.T, fixture *claimsPostgreSQLFixture) *Service {
			if _, err := fixture.conn.Exec(context.Background(), `CREATE FUNCTION reject_delivered_replacement_event() RETURNS trigger
				LANGUAGE plpgsql AS $$ BEGIN IF NEW.event_type='DELIVERED' THEN RAISE EXCEPTION 'reject delivered event'; END IF; RETURN NEW; END $$;
				CREATE TRIGGER reject_delivered_replacement_event BEFORE INSERT ON replacement_events
				FOR EACH ROW EXECUTE FUNCTION reject_delivered_replacement_event();`); err != nil {
				t.Fatal(err)
			}
			return fixture.service
		}},
		{"Detail", func(_ *testing.T, fixture *claimsPostgreSQLFixture) *Service {
			repository := NewRepository(fixture.conn)
			return NewService(&failingDeliveryDetailTransactor{repository: repository}, repository)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newClaimsPostgreSQLFixture(t)
			claim, prepared, productID := fixture.createPreparedReplacement(t, "deliver-rollback-"+test.name,
				fixture.userID, nil, fixture.userID, "KG", "1.250", "5.000")
			stockBefore, movementBefore := fixture.replacementStockState(t, productID, prepared.ID)
			service := test.configure(t, fixture)
			if _, err := service.DeliverReplacement(context.Background(), DeliverReplacementCommand{
				AdminUserID: fixture.adminID, ReplacementID: prepared.ID,
			}); err == nil {
				t.Fatalf("expected %s failure", test.name)
			}
			fixture.assertPreparedDeliveryRollback(t, claim.ID, prepared.ID, productID, stockBefore, movementBefore)
		})
	}
}

func TestClaimsRepositorySerializesConcurrentReplacementDeliveryPostgreSQL(t *testing.T) {
	fixture := newClaimsPostgreSQLFixture(t)
	_, prepared, productID := fixture.createPreparedReplacement(t, "deliver-concurrent",
		fixture.userID, nil, fixture.userID, "PIECE", "1.000", "5.000")
	secondAdminID := fixture.createUser(t, "ADMIN", "INDIVIDUAL", true, "second-delivery-admin")
	stockBefore, movementBefore := fixture.replacementStockState(t, productID, prepared.ID)
	services, closeConnections := fixture.concurrentServices(t, 2)
	defer closeConnections()
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wait sync.WaitGroup
	for index, adminID := range []int64{fixture.adminID, secondAdminID} {
		wait.Add(1)
		go func(service *Service, id int64) {
			defer wait.Done()
			<-start
			_, err := service.DeliverReplacement(context.Background(), DeliverReplacementCommand{
				AdminUserID: id, ReplacementID: prepared.ID,
			})
			errs <- err
		}(services[index], adminID)
	}
	close(start)
	wait.Wait()
	close(errs)
	var succeeded, terminal int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrInvalidReplacementTransition):
			terminal++
		default:
			t.Fatalf("unexpected concurrent error: %v", err)
		}
	}
	stockAfter, movementAfter := fixture.replacementStockState(t, productID, prepared.ID)
	var status string
	var guard, deliveredEvents int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT status::text,
		(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='DELIVERED')
		FROM replacements WHERE id=$1`, prepared.ID).Scan(&status, &guard, &deliveredEvents); err != nil {
		t.Fatal(err)
	}
	if succeeded != 1 || terminal != 1 || status != "DELIVERED" || guard != 0 || deliveredEvents != 1 ||
		stockAfter != stockBefore || movementAfter != movementBefore {
		t.Fatalf("success/terminal/status/guard/events/stock/movements=%d/%d/%s/%d/%d/%s→%s/%d→%d",
			succeeded, terminal, status, guard, deliveredEvents, stockBefore, stockAfter, movementBefore, movementAfter)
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

type failingDeliveryDetailTransactor struct {
	repository *PostgreSQLRepository
}

func (transactor *failingDeliveryDetailTransactor) WithinTransaction(
	ctx context.Context,
	fn func(TransactionStore) error,
) error {
	tx, err := transactor.repository.begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	store := &failingDeliveryDetailStore{TransactionStore: &postgresTransactionStore{db: tx}}
	if err := fn(store); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type failingDeliveryDetailStore struct {
	TransactionStore
}

func (*failingDeliveryDetailStore) LoadClaimDetail(context.Context, int64) (ClaimDetail, error) {
	return ClaimDetail{}, errors.New("forced delivered Claim detail failure")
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

func (fixture *claimsPostgreSQLFixture) createPendingReplacement(
	t *testing.T,
	suffix string,
	customerID int64,
	companyID *int64,
	createdByID int64,
	unit, quantity string,
) (Claim, Replacement, int64) {
	t.Helper()
	orderID, itemID := fixture.createOrder(t, suffix, customerID, companyID, createdByID, "DELIVERED", unit, "10.000")
	claim := fixture.createClaim(t, orderID, itemID, quantity)
	detail, err := fixture.service.AcceptClaim(context.Background(), AcceptClaimCommand{
		AdminUserID: fixture.adminID, ClaimID: claim.ID, OutcomeType: ClaimOutcomeReplacement,
	})
	if err != nil || detail.Replacement == nil || detail.Replacement.ProductID == nil {
		t.Fatalf("accept Replacement/error=%+v/%v", detail.Replacement, err)
	}
	return claim, *detail.Replacement, *detail.Replacement.ProductID
}

func (fixture *claimsPostgreSQLFixture) createPreparedReplacement(
	t *testing.T,
	suffix string,
	customerID int64,
	companyID *int64,
	createdByID int64,
	unit, quantity, stock string,
) (Claim, Replacement, int64) {
	t.Helper()
	claim, pending, productID := fixture.createPendingReplacement(t, suffix, customerID, companyID, createdByID, unit, quantity)
	if _, err := fixture.conn.Exec(context.Background(), `UPDATE stocks SET quantity=$2::numeric WHERE product_id=$1`, productID, stock); err != nil {
		t.Fatal(err)
	}
	detail, err := fixture.service.PrepareReplacement(context.Background(), PrepareReplacementCommand{
		AdminUserID: fixture.adminID, ReplacementID: pending.ID,
	})
	if err != nil || detail.Replacement == nil {
		t.Fatalf("prepare Replacement/error=%+v/%v", detail.Replacement, err)
	}
	return claim, *detail.Replacement, productID
}

func (fixture *claimsPostgreSQLFixture) replacementStockState(
	t *testing.T,
	productID, replacementID int64,
) (string, int) {
	t.Helper()
	var stock string
	var movements int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT quantity::text,
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$2)
		FROM stocks WHERE product_id=$1`, productID, replacementID).Scan(&stock, &movements); err != nil {
		t.Fatal(err)
	}
	return stock, movements
}

func (fixture *claimsPostgreSQLFixture) assertPreparedDeliveryRollback(
	t *testing.T,
	claimID, replacementID, productID int64,
	stockBefore string,
	movementBefore int,
) {
	t.Helper()
	loaded, err := fixture.service.GetClaim(context.Background(), claimID)
	if err != nil || loaded.Replacement == nil || loaded.Replacement.Status != ReplacementStatusPrepared ||
		loaded.Replacement.DeliveredByAdminUserID != nil || loaded.Replacement.DeliveredAt != nil ||
		len(loaded.Replacement.Events) != 2 {
		t.Fatalf("rolled back Replacement/error=%+v/%v", loaded.Replacement, err)
	}
	stockAfter, movementAfter := fixture.replacementStockState(t, productID, replacementID)
	var guard, deliveredEvents int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='DELIVERED')`,
		replacementID).Scan(&guard, &deliveredEvents); err != nil {
		t.Fatal(err)
	}
	if stockAfter != stockBefore || movementAfter != movementBefore || guard != 1 || deliveredEvents != 0 {
		t.Fatalf("stock/movements/guard/events=%s→%s/%d→%d/%d/%d",
			stockBefore, stockAfter, movementBefore, movementAfter, guard, deliveredEvents)
	}
}

func (fixture *claimsPostgreSQLFixture) assertPendingReplacement(
	t *testing.T,
	claimID, replacementID, productID int64,
	stockBefore *string,
	stockPresent bool,
) {
	t.Helper()
	detail, err := fixture.service.GetClaim(context.Background(), claimID)
	if err != nil || detail.Replacement == nil || detail.Replacement.Status != ReplacementStatusPending ||
		detail.Replacement.PlannedDeliveryDate != nil || detail.Replacement.PreparedByAdminUserID != nil ||
		detail.Replacement.PreparedAt != nil || len(detail.Replacement.Events) != 1 ||
		detail.Replacement.Events[0].EventType != ReplacementEventCreated {
		t.Fatalf("pending Replacement/error=%+v/%v", detail.Replacement, err)
	}
	var movements, preparedEvents, guards int
	if err := fixture.conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$1),
		(SELECT COUNT(*) FROM replacement_events WHERE replacement_id=$1 AND event_type='PREPARED'),
		(SELECT COUNT(*) FROM active_replacement_products WHERE replacement_id=$1 AND product_id=$2)`,
		replacementID, productID).Scan(&movements, &preparedEvents, &guards); err != nil {
		t.Fatal(err)
	}
	if movements != 0 || preparedEvents != 0 || guards != 1 {
		t.Fatalf("movements/prepared events/guard=%d/%d/%d", movements, preparedEvents, guards)
	}
	var stock string
	err = fixture.conn.QueryRow(context.Background(), `SELECT quantity::text FROM stocks WHERE product_id=$1`, productID).Scan(&stock)
	if stockPresent {
		if err != nil || stockBefore == nil || stock != *stockBefore {
			t.Fatalf("stock=%q expected=%v error=%v", stock, stockBefore, err)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing stock error=%v", err)
	}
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
         total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents,customer_type)
        VALUES($1,$2,$3,$4,$5,'INVOICE','PENDING',CURRENT_DATE,$6,$7,$8,'0210000000',
               'Street','1000','City','CH',$9,$10,1250.000,1250,101,1351,'CENT','CENT',0,
               CASE WHEN $3::bigint IS NULL THEN 'INDIVIDUAL'::customer_type ELSE 'COMPANY'::customer_type END)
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
	return fixture.createOrderItemForProduct(t, orderID, productID, suffix, unit, quantity)
}

func (fixture *claimsPostgreSQLFixture) createOrderItemForProduct(
	t *testing.T,
	orderID, productID int64,
	suffix, unit, quantity string,
) int64 {
	t.Helper()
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
