package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/claims"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

type adminClaimsIntegrationValidator struct{ adminID int64 }

type adminClaimsIntegrationCreditNote struct {
	ID                   string  `json:"id"`
	ClaimOutcomeID       string  `json:"claim_outcome_id"`
	SourceInvoiceID      string  `json:"source_invoice_id"`
	OwnerUserID          *string `json:"owner_user_id"`
	OwnerCompanyID       *string `json:"owner_company_id"`
	InitialAmount        string  `json:"initial_amount_cents"`
	RemainingAmount      string  `json:"remaining_amount_cents"`
	CreatedByAdminUserID string  `json:"created_by_admin_user_id"`
	CreatedAt            string  `json:"created_at"`
}

type adminClaimsIntegrationDetail struct {
	Claim struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"claim"`
	Outcome *struct {
		ID                   string `json:"id"`
		ClaimID              string `json:"claim_id"`
		Type                 string `json:"type"`
		CreatedByAdminUserID string `json:"created_by_admin_user_id"`
		CreatedAt            string `json:"created_at"`
	} `json:"outcome"`
	CreditNote  *adminClaimsIntegrationCreditNote  `json:"credit_note"`
	Replacement *adminClaimsIntegrationReplacement `json:"replacement"`
	Events      []struct {
		EventType            string `json:"event_type"`
		CreatedByAdminUserID string `json:"created_by_admin_user_id"`
	} `json:"events"`
}

type adminClaimsIntegrationReplacement struct {
	ID                     string  `json:"id"`
	ClaimOutcomeID         string  `json:"claim_outcome_id"`
	ProductID              *string `json:"product_id"`
	ProductReference       string  `json:"product_reference"`
	ProductName            string  `json:"product_name"`
	ProductUnit            string  `json:"product_unit"`
	Quantity               string  `json:"quantity"`
	DeliveryAddress        string  `json:"delivery_address"`
	DeliveryPostalCode     string  `json:"delivery_postal_code"`
	DeliveryLocality       string  `json:"delivery_locality"`
	DeliveryCountry        string  `json:"delivery_country"`
	Status                 string  `json:"status"`
	PlannedDeliveryDate    *string `json:"planned_delivery_date"`
	CreatedByAdminUserID   string  `json:"created_by_admin_user_id"`
	CreatedAt              string  `json:"created_at"`
	UpdatedAt              string  `json:"updated_at"`
	PreparedByAdminUserID  *string `json:"prepared_by_admin_user_id"`
	PreparedAt             *string `json:"prepared_at"`
	DeliveredByAdminUserID *string `json:"delivered_by_admin_user_id"`
	DeliveredAt            *string `json:"delivered_at"`
	Events                 []struct {
		ID            string `json:"id"`
		ReplacementID string `json:"replacement_id"`
		EventType     string `json:"event_type"`
		AdminUserID   string `json:"admin_user_id"`
		CreatedAt     string `json:"created_at"`
	} `json:"events"`
}

func (validator adminClaimsIntegrationValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return sessions.Identity{UserID: validator.adminID, Role: "ADMIN", CustomerType: "INDIVIDUAL"}, nil
}
func (validator adminClaimsIntegrationValidator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return sessions.Identity{UserID: validator.adminID, Role: "ADMIN", CustomerType: "INDIVIDUAL"}, nil
}

// Ce scénario bout en bout traverse session, CSRF, routeur et PostgreSQL afin de vérifier que le
// contrat HTTP produit exactement le lifecycle Claim persistant attendu.
func TestAdminClaimsHTTPPostgreSQLEndToEnd(t *testing.T) {
	conn := isolatedAdminClaimsHTTPDatabase(t)
	stamp := time.Now().UnixNano()
	adminID := insertAdminClaimsHTTPUser(t, conn, stamp, "ADMIN", "admin")
	customerID := insertAdminClaimsHTTPUser(t, conn, stamp, "USER", "customer")
	orderID, itemID := insertAdminClaimsHTTPOrder(t, conn, stamp, customerID)

	repository := claims.NewRepository(conn)
	handler := claims.NewHandler(claims.NewService(repository, repository))
	cookieConfig := auth.CookieConfig{LocalHTTP: true}
	validator := adminClaimsIntegrationValidator{adminID: adminID}
	router := NewRouter(
		auth.NewHandler(nil, nil, cookieConfig), catalog.NewHandler(nil, nil), categories.NewHandler(nil),
		subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil),
		auth.RequireAuthentication(validator, cookieConfig), auth.RequireMutationAuthentication(validator, cookieConfig),
		ApplicationHandlers{Claims: handler},
	)

	description := "Produit abîmé pendant la livraison"
	postBody := fmt.Sprintf(`{"order_id":%q,"order_item_id":%q,"claimed_quantity":"2.500","reason":"QUALITY_PROBLEM","description":%q}`,
		strconv.FormatInt(orderID, 10), strconv.FormatInt(itemID, 10), description)
	post := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims", postBody, true)
	if post.Code != http.StatusCreated || post.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("POST status/headers/body=%d %v %s", post.Code, post.Header(), post.Body.String())
	}
	var created struct {
		ID                   string  `json:"id"`
		OrderID              string  `json:"order_id"`
		OrderItemID          string  `json:"order_item_id"`
		Status               string  `json:"status"`
		ClaimedQuantity      string  `json:"claimed_quantity"`
		CreatedByAdminUserID string  `json:"created_by_admin_user_id"`
		Description          *string `json:"description"`
	}
	decodeAdminClaimsIntegration(t, post, &created)
	if created.ID == "" || created.OrderID != strconv.FormatInt(orderID, 10) || created.OrderItemID != strconv.FormatInt(itemID, 10) || created.Status != "OPEN" || created.ClaimedQuantity != "2.500" || created.CreatedByAdminUserID != strconv.FormatInt(adminID, 10) || created.Description == nil || *created.Description != description {
		t.Fatalf("created=%+v", created)
	}

	list := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims?status=OPEN&order_number=FS-20260915-000001", "", false)
	if list.Code != http.StatusOK {
		t.Fatalf("GET list status/body=%d %s", list.Code, list.Body.String())
	}
	var page struct {
		Items []struct {
			Claim struct {
				ID              string `json:"id"`
				Status          string `json:"status"`
				ClaimedQuantity string `json:"claimed_quantity"`
			} `json:"claim"`
			Order struct {
				Number          string `json:"number"`
				CustomerUserID  string `json:"customer_user_id"`
				CreatedByUserID string `json:"created_by_user_id"`
			} `json:"order"`
			Item struct {
				ProductReference string `json:"product_reference"`
				ProductName      string `json:"product_name"`
				ProductUnit      string `json:"product_unit"`
				OrderedQuantity  string `json:"ordered_quantity"`
			} `json:"item"`
		} `json:"items"`
		Total string `json:"total"`
	}
	decodeAdminClaimsIntegration(t, list, &page)
	if page.Total != "1" || len(page.Items) != 1 || page.Items[0].Claim.ID != created.ID || page.Items[0].Claim.Status != "OPEN" || page.Items[0].Claim.ClaimedQuantity != "2.500" || page.Items[0].Order.CustomerUserID != strconv.FormatInt(customerID, 10) || page.Items[0].Order.CreatedByUserID != strconv.FormatInt(customerID, 10) || page.Items[0].Item.ProductReference == "" || page.Items[0].Item.ProductName != "Snapshot HTTP" || page.Items[0].Item.ProductUnit != "KG" || page.Items[0].Item.OrderedQuantity != "10.000" || strings.Contains(list.Body.String(), `"credit_note"`) {
		t.Fatalf("page=%+v body=%s", page, list.Body.String())
	}

	detailResponse := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+created.ID, "", false)
	if detailResponse.Code != http.StatusOK {
		t.Fatalf("GET detail status/body=%d %s", detailResponse.Code, detailResponse.Body.String())
	}
	var detail struct {
		Claim struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"claim"`
		Item struct {
			ProductDetail    *string `json:"product_detail"`
			ProductOrigin    *string `json:"product_origin"`
			UnitPriceCents   int32   `json:"unit_price_cents"`
			VATRate          string  `json:"vat_rate"`
			LineHTExactCents string  `json:"line_ht_exact_cents"`
			LineTotalCents   string  `json:"line_total_cents"`
		} `json:"item"`
		Events []struct {
			EventType            string `json:"event_type"`
			CreatedByAdminUserID string `json:"created_by_admin_user_id"`
		} `json:"events"`
		Outcome    any `json:"outcome"`
		CreditNote any `json:"credit_note"`
	}
	decodeAdminClaimsIntegration(t, detailResponse, &detail)
	if detail.Claim.ID != created.ID || detail.Claim.Status != "OPEN" || detail.Outcome != nil || detail.CreditNote != nil || detail.Item.ProductDetail == nil || *detail.Item.ProductDetail != "Historical detail" || detail.Item.ProductOrigin == nil || *detail.Item.ProductOrigin != "CH" || detail.Item.UnitPriceCents != 125 || detail.Item.VATRate != "8.10" || detail.Item.LineHTExactCents != "1250.000" || detail.Item.LineTotalCents != "1250" || len(detail.Events) != 1 || detail.Events[0].EventType != "CREATED" || detail.Events[0].CreatedByAdminUserID != strconv.FormatInt(adminID, 10) {
		t.Fatalf("detail=%+v body=%s", detail, detailResponse.Body.String())
	}

	var outcomes int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM claim_outcomes WHERE claim_id=$1`, created.ID).Scan(&outcomes); err != nil || outcomes != 0 {
		t.Fatalf("claim outcomes=%d error=%v", outcomes, err)
	}

	accept := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+created.ID+"/accept",
		`{"outcome":{"type":"CREDIT_NOTE"},"decision_comment":"Avoir accordé"}`, true)
	accepted := assertAdminClaimsDecisionResponse(t, accept, created.ID, "ACCEPTED", "CREDIT_NOTE", "ACCEPTED", adminID)
	acceptedGet := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+created.ID, "", false)
	loaded := assertAdminClaimsDecisionResponse(t, acceptedGet, created.ID, "ACCEPTED", "CREDIT_NOTE", "ACCEPTED", adminID)
	var sourceInvoiceID int64
	if err := conn.QueryRow(context.Background(), `SELECT id FROM invoices WHERE order_id=$1`, orderID).Scan(&sourceInvoiceID); err != nil {
		t.Fatal(err)
	}
	if accepted.CreditNote == nil || loaded.CreditNote == nil || !sameAdminClaimsIntegrationCreditNote(accepted.CreditNote, loaded.CreditNote) ||
		accepted.CreditNote.ClaimOutcomeID != accepted.Outcome.ID ||
		accepted.CreditNote.SourceInvoiceID != strconv.FormatInt(sourceInvoiceID, 10) ||
		accepted.CreditNote.OwnerUserID == nil || *accepted.CreditNote.OwnerUserID != strconv.FormatInt(customerID, 10) ||
		accepted.CreditNote.OwnerCompanyID != nil || accepted.CreditNote.InitialAmount != "338" ||
		accepted.CreditNote.RemainingAmount != "338" || accepted.CreditNote.CreatedByAdminUserID != strconv.FormatInt(adminID, 10) ||
		accepted.CreditNote.CreatedAt != accepted.Outcome.CreatedAt {
		t.Fatalf("accepted/loaded Credit Note=%+v/%+v", accepted.CreditNote, loaded.CreditNote)
	}
	secondDecision := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+created.ID+"/refuse", `{}`, true)
	if secondDecision.Code != http.StatusConflict || !strings.Contains(secondDecision.Body.String(), `"code":"claim_already_resolved"`) {
		t.Fatalf("second decision status/body=%d %s", secondDecision.Code, secondDecision.Body.String())
	}
	var creditNotes int
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM credit_notes AS note
		JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id WHERE outcome.claim_id=$1`, created.ID).Scan(&creditNotes); err != nil || creditNotes != 1 {
		t.Fatalf("credit notes=%d error=%v", creditNotes, err)
	}

	productID := insertAdminClaimsHTTPProduct(t, conn, stamp)
	if _, err := conn.Exec(context.Background(), `UPDATE order_items SET product_id=$2 WHERE id=$1`, itemID, productID); err != nil {
		t.Fatal(err)
	}
	replacementClaimID := createAdminClaimsIntegrationClaim(t, router, orderID, itemID, "1.000")
	replacement := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+replacementClaimID+"/accept",
		`{"outcome":{"type":"REPLACEMENT"},"decision_comment":null}`, true)
	pending := assertAdminClaimsDecisionResponse(t, replacement, replacementClaimID, "ACCEPTED", "REPLACEMENT", "ACCEPTED", adminID)
	if pending.Replacement == nil || pending.Replacement.Status != "PENDING" || pending.Replacement.ProductID == nil ||
		*pending.Replacement.ProductID != strconv.FormatInt(productID, 10) || pending.Replacement.Quantity != "1.000" ||
		pending.Replacement.PlannedDeliveryDate != nil || len(pending.Replacement.Events) != 1 || pending.Replacement.Events[0].EventType != "CREATED" {
		t.Fatalf("pending Replacement=%+v", pending.Replacement)
	}
	pendingGet := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+replacementClaimID, "", false)
	loadedPending := assertAdminClaimsDecisionResponse(t, pendingGet, replacementClaimID, "ACCEPTED", "REPLACEMENT", "ACCEPTED", adminID)
	if loadedPending.Replacement == nil || loadedPending.Replacement.ID != pending.Replacement.ID || loadedPending.Replacement.Status != "PENDING" {
		t.Fatalf("loaded pending=%+v", loadedPending.Replacement)
	}
	deliverPending := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/replacements/"+pending.Replacement.ID+"/deliver", `{}`, true)
	if deliverPending.Code != http.StatusConflict || !strings.Contains(deliverPending.Body.String(), `"code":"invalid_replacement_transition"`) {
		t.Fatalf("deliver pending=%d %s", deliverPending.Code, deliverPending.Body.String())
	}
	prepare := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/replacements/"+pending.Replacement.ID+"/prepare", `{}`, true)
	prepared := assertAdminClaimsReplacementResponse(t, prepare, replacementClaimID, "PREPARED", 2, adminID)
	if prepared.Replacement.PlannedDeliveryDate == nil || prepared.Replacement.PreparedAt == nil || prepared.Replacement.PreparedByAdminUserID == nil || prepared.Replacement.DeliveredAt != nil {
		t.Fatalf("prepared Replacement=%+v", prepared.Replacement)
	}
	preparedGet := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+replacementClaimID, "", false)
	assertAdminClaimsReplacementResponse(t, preparedGet, replacementClaimID, "PREPARED", 2, adminID)
	repeatPrepare := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/replacements/"+pending.Replacement.ID+"/prepare", `{}`, true)
	if repeatPrepare.Code != http.StatusConflict || !strings.Contains(repeatPrepare.Body.String(), `"code":"invalid_replacement_transition"`) {
		t.Fatalf("repeat prepare=%d %s", repeatPrepare.Code, repeatPrepare.Body.String())
	}
	deliver := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/replacements/"+pending.Replacement.ID+"/deliver", `{}`, true)
	delivered := assertAdminClaimsReplacementResponse(t, deliver, replacementClaimID, "DELIVERED", 3, adminID)
	if delivered.Replacement.DeliveredAt == nil || delivered.Replacement.DeliveredByAdminUserID == nil || delivered.Replacement.PlannedDeliveryDate == nil || *delivered.Replacement.PlannedDeliveryDate != *prepared.Replacement.PlannedDeliveryDate {
		t.Fatalf("delivered=%+v", delivered.Replacement)
	}
	repeatDeliver := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/replacements/"+pending.Replacement.ID+"/deliver", `{}`, true)
	if repeatDeliver.Code != http.StatusConflict || !strings.Contains(repeatDeliver.Body.String(), `"code":"invalid_replacement_transition"`) {
		t.Fatalf("repeat deliver=%d %s", repeatDeliver.Code, repeatDeliver.Body.String())
	}
	var replacementRows, movements int
	var stock string
	if err := conn.QueryRow(context.Background(), `SELECT
		(SELECT COUNT(*) FROM replacements AS replacement
		 JOIN claim_outcomes AS outcome ON outcome.id=replacement.claim_outcome_id
		 WHERE outcome.claim_id=$1),
		(SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$2),
		(SELECT quantity::text FROM stocks WHERE product_id=$3)`, replacementClaimID, pending.Replacement.ID, productID).Scan(&replacementRows, &movements, &stock); err != nil || replacementRows != 1 || movements != 1 || stock != "99.000" {
		t.Fatalf("replacement/movements/stock=%d/%d/%s error=%v", replacementRows, movements, stock, err)
	}
	if _, err := conn.Exec(context.Background(), `DELETE FROM products WHERE id=$1`, productID); err != nil {
		t.Fatalf("delete delivered product: %v", err)
	}
	deliveredGet := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+replacementClaimID, "", false)
	loadedDelivered := assertAdminClaimsReplacementResponse(t, deliveredGet, replacementClaimID, "DELIVERED", 3, adminID)
	if loadedDelivered.Replacement.ProductID != nil || loadedDelivered.Replacement.ProductReference == "" || loadedDelivered.Replacement.ProductName == "" {
		t.Fatalf("deleted product snapshot=%+v", loadedDelivered.Replacement)
	}

	insufficientProductID := insertAdminClaimsHTTPProduct(t, conn, stamp+1)
	if _, err := conn.Exec(context.Background(), `UPDATE stocks SET quantity=0 WHERE product_id=$1`, insufficientProductID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `UPDATE order_items SET product_id=$2 WHERE id=$1`, itemID, insufficientProductID); err != nil {
		t.Fatal(err)
	}
	insufficientClaimID := createAdminClaimsIntegrationClaim(t, router, orderID, itemID, "1.000")
	insufficientAccept := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+insufficientClaimID+"/accept", `{"outcome":{"type":"REPLACEMENT"}}`, true)
	insufficientPending := assertAdminClaimsDecisionResponse(t, insufficientAccept, insufficientClaimID, "ACCEPTED", "REPLACEMENT", "ACCEPTED", adminID)
	insufficientPrepare := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/replacements/"+insufficientPending.Replacement.ID+"/prepare", `{}`, true)
	if insufficientPrepare.Code != http.StatusConflict || !strings.Contains(insufficientPrepare.Body.String(), `"code":"replacement_insufficient_stock"`) {
		t.Fatalf("insufficient stock=%d %s", insufficientPrepare.Code, insufficientPrepare.Body.String())
	}
	insufficientGet := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+insufficientClaimID, "", false)
	insufficientLoaded := assertAdminClaimsDecisionResponse(t, insufficientGet, insufficientClaimID, "ACCEPTED", "REPLACEMENT", "ACCEPTED", adminID)
	var insufficientMovements int
	if insufficientLoaded.Replacement.Status != "PENDING" || len(insufficientLoaded.Replacement.Events) != 1 {
		t.Fatalf("insufficient pending=%+v", insufficientLoaded.Replacement)
	}
	if err := conn.QueryRow(context.Background(), `SELECT COUNT(*) FROM stock_movements WHERE replacement_id=$1`, insufficientLoaded.Replacement.ID).Scan(&insufficientMovements); err != nil || insufficientMovements != 0 {
		t.Fatalf("insufficient movements=%d error=%v", insufficientMovements, err)
	}

	refusedID := createAdminClaimsIntegrationClaim(t, router, orderID, itemID, "1.000")
	refused := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+refusedID+"/refuse",
		`{"decision_comment":"Refus motivé"}`, true)
	assertAdminClaimsDecisionResponse(t, refused, refusedID, "REFUSED", "", "REFUSED", adminID)

	splitItemID := insertAdminClaimsHTTPItem(t, conn, orderID, stamp, "split", "1.000", 199, "8.10", "199.000", "199")
	firstSplitID := createAdminClaimsIntegrationClaim(t, router, orderID, splitItemID, "0.500")
	firstSplit := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+firstSplitID+"/accept",
		`{"outcome":{"type":"CREDIT_NOTE"}}`, true)
	firstSplitDetail := assertAdminClaimsDecisionResponse(t, firstSplit, firstSplitID, "ACCEPTED", "CREDIT_NOTE", "ACCEPTED", adminID)
	secondSplitID := createAdminClaimsIntegrationClaim(t, router, orderID, splitItemID, "0.500")
	secondSplit := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+secondSplitID+"/accept",
		`{"outcome":{"type":"CREDIT_NOTE"}}`, true)
	secondSplitDetail := assertAdminClaimsDecisionResponse(t, secondSplit, secondSplitID, "ACCEPTED", "CREDIT_NOTE", "ACCEPTED", adminID)
	if firstSplitDetail.CreditNote.InitialAmount != "108" || secondSplitDetail.CreditNote.InitialAmount != "107" {
		t.Fatalf("split Credit Notes=%+v/%+v", firstSplitDetail.CreditNote, secondSplitDetail.CreditNote)
	}
	var splitTotal string
	if err := conn.QueryRow(context.Background(), `SELECT SUM(note.initial_amount_cents)::text
		FROM credit_notes AS note JOIN claim_outcomes AS outcome ON outcome.id=note.claim_outcome_id
		JOIN claims AS claim ON claim.id=outcome.claim_id WHERE claim.order_item_id=$1`, splitItemID).Scan(&splitTotal); err != nil || splitTotal != "215" {
		t.Fatalf("split Credit Note total=%s error=%v", splitTotal, err)
	}

	zeroItemID := insertAdminClaimsHTTPItem(t, conn, orderID, stamp, "zero", "0.001", 1, "0", "0.001", "0")
	zeroClaimID := createAdminClaimsIntegrationClaim(t, router, orderID, zeroItemID, "0.001")
	zeroAccept := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims/"+zeroClaimID+"/accept",
		`{"outcome":{"type":"CREDIT_NOTE"}}`, true)
	if zeroAccept.Code != http.StatusConflict ||
		!strings.Contains(zeroAccept.Body.String(), `"code":"credit_note_amount_too_small"`) ||
		!strings.Contains(zeroAccept.Body.String(), "Le montant de cette réclamation est insuffisant pour créer un avoir.") {
		t.Fatalf("zero Credit Note status/body=%d %s", zeroAccept.Code, zeroAccept.Body.String())
	}
	zeroGet := adminClaimsIntegrationRequest(t, router, http.MethodGet, "/admin/claims/"+zeroClaimID, "", false)
	var zeroDetail adminClaimsIntegrationDetail
	decodeAdminClaimsIntegration(t, zeroGet, &zeroDetail)
	if zeroGet.Code != http.StatusOK || zeroDetail.Claim.Status != "OPEN" || zeroDetail.Outcome != nil || zeroDetail.CreditNote != nil {
		t.Fatalf("zero Credit Note detail=%+v body=%s", zeroDetail, zeroGet.Body.String())
	}
}

func sameAdminClaimsIntegrationCreditNote(first, second *adminClaimsIntegrationCreditNote) bool {
	return first.ID == second.ID && first.ClaimOutcomeID == second.ClaimOutcomeID &&
		first.SourceInvoiceID == second.SourceInvoiceID && sameAdminClaimsIntegrationString(first.OwnerUserID, second.OwnerUserID) &&
		sameAdminClaimsIntegrationString(first.OwnerCompanyID, second.OwnerCompanyID) &&
		first.InitialAmount == second.InitialAmount && first.RemainingAmount == second.RemainingAmount &&
		first.CreatedByAdminUserID == second.CreatedByAdminUserID && first.CreatedAt == second.CreatedAt
}

func sameAdminClaimsIntegrationString(first, second *string) bool {
	return first == nil && second == nil || first != nil && second != nil && *first == *second
}

func createAdminClaimsIntegrationClaim(t *testing.T, router http.Handler, orderID, itemID int64, quantity string) string {
	t.Helper()
	body := fmt.Sprintf(`{"order_id":%q,"order_item_id":%q,"claimed_quantity":%q,"reason":"QUALITY_PROBLEM"}`,
		strconv.FormatInt(orderID, 10), strconv.FormatInt(itemID, 10), quantity)
	response := adminClaimsIntegrationRequest(t, router, http.MethodPost, "/admin/claims", body, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("create Claim status/body=%d %s", response.Code, response.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	decodeAdminClaimsIntegration(t, response, &created)
	return created.ID
}

func assertAdminClaimsDecisionResponse(
	t *testing.T,
	response *httptest.ResponseRecorder,
	claimID, status, outcomeType, eventType string,
	adminID int64,
) adminClaimsIntegrationDetail {
	t.Helper()
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("decision status/headers/body=%d %v %s", response.Code, response.Header(), response.Body.String())
	}
	var detail adminClaimsIntegrationDetail
	decodeAdminClaimsIntegration(t, response, &detail)
	if detail.Claim.ID != claimID || detail.Claim.Status != status || len(detail.Events) != 2 ||
		detail.Events[1].EventType != eventType || detail.Events[1].CreatedByAdminUserID != strconv.FormatInt(adminID, 10) {
		t.Fatalf("decision detail=%+v body=%s", detail, response.Body.String())
	}
	if outcomeType == "" {
		if detail.Outcome != nil || detail.CreditNote != nil || detail.Replacement != nil {
			t.Fatalf("unexpected materialization=%+v/%+v/%+v", detail.Outcome, detail.CreditNote, detail.Replacement)
		}
		return detail
	}
	if detail.Outcome == nil || detail.Outcome.ID == "" || detail.Outcome.ClaimID != claimID ||
		detail.Outcome.Type != outcomeType || detail.Outcome.CreatedByAdminUserID != strconv.FormatInt(adminID, 10) ||
		detail.Outcome.CreatedAt == "" {
		t.Fatalf("outcome=%+v", detail.Outcome)
	}
	if outcomeType == "CREDIT_NOTE" && detail.CreditNote == nil {
		t.Fatalf("missing Credit Note body=%s", response.Body.String())
	}
	if outcomeType != "CREDIT_NOTE" && detail.CreditNote != nil {
		t.Fatalf("unexpected Credit Note=%+v", detail.CreditNote)
	}
	if outcomeType == "REPLACEMENT" && detail.Replacement == nil {
		t.Fatalf("missing Replacement body=%s", response.Body.String())
	}
	if outcomeType != "REPLACEMENT" && detail.Replacement != nil {
		t.Fatalf("unexpected Replacement=%+v", detail.Replacement)
	}
	return detail
}

func assertAdminClaimsReplacementResponse(t *testing.T, response *httptest.ResponseRecorder, claimID, status string, eventCount int, adminID int64) adminClaimsIntegrationDetail {
	t.Helper()
	detail := assertAdminClaimsDecisionResponse(t, response, claimID, "ACCEPTED", "REPLACEMENT", "ACCEPTED", adminID)
	if detail.Replacement.Status != status || len(detail.Replacement.Events) != eventCount ||
		detail.Replacement.Events[eventCount-1].EventType != status ||
		detail.Replacement.Events[eventCount-1].AdminUserID != strconv.FormatInt(adminID, 10) {
		t.Fatalf("Replacement detail=%+v body=%s", detail.Replacement, response.Body.String())
	}
	return detail
}

func isolatedAdminClaimsHTTPDatabase(t *testing.T) *pgx.Conn {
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
	databaseName := fmt.Sprintf("foodshop_admin_claims_http_%d", time.Now().UnixNano())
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
		t.Fatal("connect isolated database")
	}
	if err := migrations.NewRunner(conn, "../../migrations").Run(); err != nil {
		_ = conn.Close(context.Background())
		_, _ = adminConn.Exec(context.Background(), "DROP DATABASE "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(context.Background())
		t.Fatalf("migrate isolated database through 066: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = conn.Close(ctx)
		_, _ = adminConn.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)")
		_ = adminConn.Close(ctx)
	})
	return conn
}

func insertAdminClaimsHTTPUser(t *testing.T, conn *pgx.Conn, stamp int64, role, suffix string) int64 {
	t.Helper()
	var id int64
	err := conn.QueryRow(context.Background(), `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role,active,customer_number)
        VALUES($1,'hash','Claims',$2,'INDIVIDUAL',$3,TRUE,$4) RETURNING id`,
		fmt.Sprintf("claims-http-%s-%d@example.invalid", suffix, stamp), suffix, role,
		fmt.Sprintf("CH-%s-%d", suffix, stamp)).Scan(&id)
	if err != nil {
		t.Fatalf("insert %s: %v", suffix, err)
	}
	return id
}

func insertAdminClaimsHTTPOrder(t *testing.T, conn *pgx.Conn, stamp, customerID int64) (int64, int64) {
	t.Helper()
	var orderID int64
	err := conn.QueryRow(context.Background(), `INSERT INTO orders
        (order_number,customer_user_id,created_by_user_id,status,payment_mode,payment_status,
         planned_delivery_date,customer_number,customer_name,customer_email,customer_phone,
         delivery_address,delivery_postal_code,delivery_locality,delivery_country,
         idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,
         total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents,customer_type)
        VALUES($1,$2,$2,'DELIVERED','DELIVERY','PENDING',CURRENT_DATE,$3,'Customer HTTP',$4,
               '0210000000','Street','1000','City','CH',$5,$6,1250.000,1250,101,1351,'CENT','CENT',0,'INDIVIDUAL')
		RETURNING id`, "FS-20260915-000001", customerID, fmt.Sprintf("C-%d", stamp),
		fmt.Sprintf("customer-%d@example.invalid", stamp), fmt.Sprintf("claim-http-%d", stamp), make([]byte, 32)).Scan(&orderID)
	if err != nil {
		t.Fatalf("insert Order: %v", err)
	}
	if _, err := conn.Exec(context.Background(), `INSERT INTO invoices
		(invoice_number,order_id,customer_name,billing_address,billing_postal_code,billing_locality,billing_country,
		 total_ht_cents,total_vat_cents,total_ttc_cents,total_ttc_rounding_policy,cash_rounding_cents,
		 seller_legal_name,seller_address,seller_postal_code,seller_locality,seller_country,seller_email,seller_phone,
		 document_policy)
		SELECT $1,$2,'Customer HTTP','Street','1000','City','CH',1250,101,1351,'CENT',0,
		       legal_name,address,postal_code,locality,country,email,phone,'STANDARD_V1'
		FROM seller_settings WHERE id=1`, fmt.Sprintf("INV-20990101-%06d", stamp%1_000_000), orderID); err != nil {
		t.Fatalf("insert Invoice: %v", err)
	}
	var itemID int64
	err = conn.QueryRow(context.Background(), `INSERT INTO order_items
        (order_id,product_reference,product_name,product_detail,product_origin,quantity,
         unit_price_cents,line_total_cents,product_unit,vat_rate,line_ht_exact_cents)
        VALUES($1,$2,'Snapshot HTTP','Historical detail','CH',10.000,125,1250,'KG',8.10,1250.000)
        RETURNING id`, orderID, fmt.Sprintf("HTTP-%d", stamp)).Scan(&itemID)
	if err != nil {
		t.Fatalf("insert OrderItem: %v", err)
	}
	return orderID, itemID
}

func insertAdminClaimsHTTPItem(
	t *testing.T,
	conn *pgx.Conn,
	orderID, stamp int64,
	suffix, quantity string,
	unitPrice int32,
	vatRate, exactHT, roundedHT string,
) int64 {
	t.Helper()
	var itemID int64
	err := conn.QueryRow(context.Background(), `INSERT INTO order_items
		(order_id,product_reference,product_name,product_detail,product_origin,quantity,
		 unit_price_cents,line_total_cents,product_unit,vat_rate,line_ht_exact_cents)
		VALUES($1,$2,'Snapshot HTTP','Historical detail','CH',$3,$4,$5::numeric,'KG',$6::numeric,$7::numeric)
		RETURNING id`, orderID, fmt.Sprintf("HTTP-%s-%d", suffix, stamp), quantity, unitPrice, roundedHT, vatRate, exactHT).Scan(&itemID)
	if err != nil {
		t.Fatalf("insert OrderItem %s: %v", suffix, err)
	}
	return itemID
}

func insertAdminClaimsHTTPProduct(t *testing.T, conn *pgx.Conn, stamp int64) int64 {
	t.Helper()
	var categoryID, subcategoryID, taxID, productID int64
	if err := conn.QueryRow(context.Background(), `INSERT INTO categories(name,customer_type) VALUES($1,'INDIVIDUAL') RETURNING id`, fmt.Sprintf("HTTP Claims category %d", stamp)).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(context.Background(), `INSERT INTO subcategories(category_id,name,customer_type) VALUES($1,$2,'INDIVIDUAL') RETURNING id`, categoryID, fmt.Sprintf("HTTP Claims subcategory %d", stamp)).Scan(&subcategoryID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(context.Background(), `SELECT id FROM tax_categories WHERE rate=8.10 ORDER BY id LIMIT 1`).Scan(&taxID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(context.Background(), `INSERT INTO products(reference,name,category_id,subcategory_id,price_cents,unit,tax_category_id,minimum_stock) VALUES($1,$2,$3,$4,125,'KG',$5,0) RETURNING id`, fmt.Sprintf("HTTP-REPLACEMENT-%d", stamp), fmt.Sprintf("HTTP Replacement %d", stamp), categoryID, subcategoryID, taxID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `INSERT INTO stocks(product_id,quantity) VALUES($1,100.000)`, productID); err != nil {
		t.Fatal(err)
	}
	return productID
}

func adminClaimsIntegrationRequest(t *testing.T, router http.Handler, method, path, body string, csrf bool) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	if csrf {
		request.Header.Set("X-CSRF-Token", "VALID_CSRF")
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func decodeAdminClaimsIntegration(t *testing.T, response *httptest.ResponseRecorder, destination any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), destination); err != nil {
		t.Fatalf("decode response: %v body=%s", err, response.Body.String())
	}
}
