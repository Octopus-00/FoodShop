package claims

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/sessions"
)

type adminClaimServiceStub struct {
	createCommand  CreateClaimCommand
	createResult   Claim
	createError    error
	createCalls    int
	listFilter     ClaimFilter
	listResult     ClaimPage
	listError      error
	listCalls      int
	getID          int64
	getResult      ClaimDetail
	getError       error
	getCalls       int
	acceptCommand  AcceptClaimCommand
	acceptResult   ClaimDetail
	acceptError    error
	acceptCalls    int
	refuseCommand  RefuseClaimCommand
	refuseResult   ClaimDetail
	refuseError    error
	refuseCalls    int
	prepareCommand PrepareReplacementCommand
	prepareResult  ClaimDetail
	prepareError   error
	prepareCalls   int
	deliverCommand DeliverReplacementCommand
	deliverResult  ClaimDetail
	deliverError   error
	deliverCalls   int
}

func (stub *adminClaimServiceStub) PrepareReplacement(_ context.Context, command PrepareReplacementCommand) (ClaimDetail, error) {
	stub.prepareCalls++
	stub.prepareCommand = command
	return stub.prepareResult, stub.prepareError
}

func (stub *adminClaimServiceStub) DeliverReplacement(_ context.Context, command DeliverReplacementCommand) (ClaimDetail, error) {
	stub.deliverCalls++
	stub.deliverCommand = command
	return stub.deliverResult, stub.deliverError
}

func (stub *adminClaimServiceStub) AcceptClaim(_ context.Context, command AcceptClaimCommand) (ClaimDetail, error) {
	stub.acceptCalls++
	stub.acceptCommand = command
	return stub.acceptResult, stub.acceptError
}
func (stub *adminClaimServiceStub) RefuseClaim(_ context.Context, command RefuseClaimCommand) (ClaimDetail, error) {
	stub.refuseCalls++
	stub.refuseCommand = command
	return stub.refuseResult, stub.refuseError
}

func (stub *adminClaimServiceStub) CreateClaim(_ context.Context, command CreateClaimCommand) (Claim, error) {
	stub.createCalls++
	stub.createCommand = command
	return stub.createResult, stub.createError
}
func (stub *adminClaimServiceStub) ListClaims(_ context.Context, filter ClaimFilter) (ClaimPage, error) {
	stub.listCalls++
	stub.listFilter = filter
	return stub.listResult, stub.listError
}
func (stub *adminClaimServiceStub) GetClaim(_ context.Context, id int64) (ClaimDetail, error) {
	stub.getCalls++
	stub.getID = id
	return stub.getResult, stub.getError
}

type adminClaimIdentityValidator struct{ identity sessions.Identity }

func (validator adminClaimIdentityValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return validator.identity, nil
}

// La suite vérifie la frontière HTTP complète des Claims : transport strict, identité Admin,
// snapshots historiques et distinction entre décision et outcome.
func TestAdminClaimCreateStrictTransportAndCommand(t *testing.T) {
	description := "Produit abîmé"
	now := time.Date(2026, 9, 15, 14, 5, 6, 123, time.FixedZone("CEST", 2*60*60))
	quantity, _ := orders.ParseQuantity("2.500")
	stub := &adminClaimServiceStub{createResult: Claim{
		ID: 9223372036854775807, OrderID: 19, OrderItemID: 27,
		Reason: ClaimReasonQualityProblem, Description: &description, Status: ClaimStatusOpen,
		ClaimedQuantity: quantity, CreatedByAdminUserID: 812, CreatedAt: now, UpdatedAt: now,
	}}
	response := executeAdminClaimCreate(stub, `{"order_id":"19","order_item_id":"27","claimed_quantity":"2.500","reason":"QUALITY_PROBLEM","description":"Produit abîmé"}`, "application/json; charset=UTF-8", "")
	if response.Code != http.StatusCreated || stub.createCalls != 1 {
		t.Fatalf("status/calls=%d/%d body=%s", response.Code, stub.createCalls, response.Body.String())
	}
	if stub.createCommand.AdminUserID != 812 || stub.createCommand.OrderID != 19 || stub.createCommand.OrderItemID != 27 ||
		stub.createCommand.ClaimedQuantity != "2.500" || stub.createCommand.Reason != ClaimReasonQualityProblem ||
		stub.createCommand.Description == nil || *stub.createCommand.Description != description {
		t.Fatalf("command=%+v", stub.createCommand)
	}
	if response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Location") != "" {
		t.Fatalf("headers=%v", response.Header())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["id"] != "9223372036854775807" || body["claimed_quantity"] != "2.500" || body["created_at"] != "2026-09-15T12:05:06.000000123Z" || body["resolved_at"] != nil {
		t.Fatalf("body=%v", body)
	}

	nullStub := &adminClaimServiceStub{createResult: stub.createResult}
	nullResponse := executeAdminClaimCreate(nullStub, `{"order_id":"19","order_item_id":"27","claimed_quantity":"1","reason":"MISSING_PRODUCT","description":null}`, "application/json", "")
	if nullResponse.Code != 201 || nullStub.createCommand.Description != nil {
		t.Fatalf("null description=%+v status=%d", nullStub.createCommand, nullResponse.Code)
	}
}

func TestAdminClaimDescriptionSQLLikeTextRemainsData(t *testing.T) {
	description := `Qualité é ç İ 東京 " ' ; -- UNION SELECT Robert'); SELECT 1;--`
	encoded, err := json.Marshal(map[string]any{
		"order_id": "19", "order_item_id": "27", "claimed_quantity": "1",
		"reason": "QUALITY_PROBLEM", "description": description,
	})
	if err != nil {
		t.Fatal(err)
	}
	stub := &adminClaimServiceStub{createResult: Claim{ID: 1, OrderID: 19, OrderItemID: 27, Status: ClaimStatusOpen, ClaimedQuantity: mustAdminClaimQuantity(t, "1"), CreatedByAdminUserID: 812}}
	response := executeAdminClaimCreate(stub, string(encoded), "application/json", "")
	if response.Code != http.StatusCreated || stub.createCalls != 1 || stub.createCommand.Description == nil || *stub.createCommand.Description != description {
		t.Fatalf("status=%d command=%+v body=%s", response.Code, stub.createCommand, response.Body.String())
	}

	private := errors.New("invalid byte sequence for encoding UTF8: 0x00 SQLSTATE 22021")
	nulStub := &adminClaimServiceStub{createError: private}
	nulBody, _ := json.Marshal(map[string]any{"order_id": "19", "order_item_id": "27", "claimed_quantity": "1", "reason": "QUALITY_PROBLEM", "description": "nul\x00value"})
	nulResponse := executeAdminClaimCreate(nulStub, string(nulBody), "application/json", "")
	if nulResponse.Code != http.StatusInternalServerError || nulStub.createCalls != 1 || strings.Contains(nulResponse.Body.String(), private.Error()) || strings.Contains(nulResponse.Body.String(), "SQLSTATE") {
		t.Fatalf("NUL failure leaked: status=%d body=%s", nulResponse.Code, nulResponse.Body.String())
	}
}

func TestAdminClaimCreateRejectsInvalidRequests(t *testing.T) {
	valid := `{"order_id":"19","order_item_id":"27","claimed_quantity":"2.500","reason":"QUALITY_PROBLEM"}`
	tests := []struct {
		name, body, contentType, query string
		status                         int
	}{
		{"empty", "", "application/json", "", 400},
		{"malformed", `{`, "application/json", "", 400},
		{"invalid utf8", string([]byte{'{', 0xff, '}'}), "application/json", "", 400},
		{"non object", `[]`, "application/json", "", 400},
		{"unknown", `{"order_id":"19","order_item_id":"27","claimed_quantity":"1","reason":"QUALITY_PROBLEM","status":"OPEN"}`, "application/json", "", 400},
		{"case variant unknown", `{"Order_ID":"19","order_item_id":"27","claimed_quantity":"1","reason":"QUALITY_PROBLEM"}`, "application/json", "", 400},
		{"duplicate", `{"order_id":"19","order_id":"20","order_item_id":"27","claimed_quantity":"1","reason":"QUALITY_PROBLEM"}`, "application/json", "", 400},
		{"trailing", valid + `{}`, "application/json", "", 400},
		{"missing content type", valid, "", "", 415},
		{"invalid content type", valid, "text/plain", "", 415},
		{"parameter", valid, "application/json; boundary=x", "", 415},
		{"query", valid, "application/json", "x=1", 400},
		{"numeric order", `{"order_id":19,"order_item_id":"27","claimed_quantity":"1","reason":"QUALITY_PROBLEM"}`, "application/json", "", 400},
		{"numeric item", `{"order_id":"19","order_item_id":27,"claimed_quantity":"1","reason":"QUALITY_PROBLEM"}`, "application/json", "", 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := &adminClaimServiceStub{}
			response := executeAdminClaimCreate(stub, test.body, test.contentType, test.query)
			if response.Code != test.status || stub.createCalls != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, stub.createCalls, response.Body.String())
			}
		})
	}
	for _, invalid := range []string{"01", "+1", " 1", "0", "-1", "9223372036854775808"} {
		t.Run("id "+invalid, func(t *testing.T) {
			stub := &adminClaimServiceStub{}
			body := strings.Replace(valid, `"19"`, strconv.Quote(invalid), 1)
			if response := executeAdminClaimCreate(stub, body, "application/json", ""); response.Code != 400 || stub.createCalls != 0 {
				t.Fatalf("id=%q status/calls=%d/%d", invalid, response.Code, stub.createCalls)
			}
		})
	}
	tooLarge := `{"order_id":"19","order_item_id":"27","claimed_quantity":"1","reason":"QUALITY_PROBLEM","description":"` + strings.Repeat("x", maxAdminClaimBody) + `"}`
	if response := executeAdminClaimCreate(&adminClaimServiceStub{}, tooLarge, "application/json", ""); response.Code != 413 {
		t.Fatalf("large status=%d", response.Code)
	}
	largeIDs := &adminClaimServiceStub{createResult: Claim{ID: 1, OrderID: 1, OrderItemID: 1, Status: ClaimStatusOpen, ClaimedQuantity: mustAdminClaimQuantity(t, "1"), CreatedByAdminUserID: 812}}
	largeResponse := executeAdminClaimCreate(largeIDs, `{"order_id":"9223372036854775807","order_item_id":"9223372036854775806","claimed_quantity":"1","reason":"MISSING_PRODUCT"}`, "application/json", "")
	if largeResponse.Code != 201 || largeIDs.createCommand.OrderID != 9223372036854775807 || largeIDs.createCommand.OrderItemID != 9223372036854775806 {
		t.Fatalf("large IDs status/command=%d %+v", largeResponse.Code, largeIDs.createCommand)
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/claims", strings.NewReader(valid))
	request.Header.Add("Content-Type", "application/json")
	request.Header.Add("Content-Type", "application/json")
	response := httptest.NewRecorder()
	auth.RequireAuthentication(adminClaimIdentityValidator{sessions.Identity{UserID: 812, Role: "ADMIN"}}, auth.CookieConfig{LocalHTTP: true})(http.HandlerFunc(NewHandler(&adminClaimServiceStub{}).Create)).ServeHTTP(response, withAdminClaimCookie(request))
	if response.Code != 415 {
		t.Fatalf("duplicate content type status=%d", response.Code)
	}
}

func TestAdminClaimCreateMapsServiceErrors(t *testing.T) {
	tests := []struct {
		err           error
		status        int
		code, message string
	}{
		{ErrInvalidQuantity, 400, "invalid_quantity", "Quantité réclamée invalide."},
		{ErrInvalidReason, 400, "invalid_reason", "Motif de réclamation invalide."},
		{ErrDescriptionRequired, 400, "invalid_description", "Description de réclamation invalide."},
		{ErrDescriptionTooLong, 400, "invalid_description", "Description de réclamation invalide."},
		{ErrAdminNotAllowed, 403, "forbidden", "Accès interdit."},
		{ErrOrderNotFound, 404, "not_found", "Ressource introuvable."},
		{ErrOrderItemNotFound, 404, "not_found", "Ressource introuvable."},
		{ErrOrderNotDelivered, 409, "order_not_delivered", "La commande doit être livrée avant de créer une réclamation."},
		{ErrClaimQuantityExceeded, 409, "claim_quantity_exceeded", "La quantité réclamée dépasse la quantité disponible."},
		{errors.New("secret database detail"), 500, "internal_error", "Une erreur interne est survenue."},
	}
	for _, test := range tests {
		stub := &adminClaimServiceStub{createError: test.err}
		response := executeAdminClaimCreate(stub, `{"order_id":"19","order_item_id":"27","claimed_quantity":"1","reason":"QUALITY_PROBLEM"}`, "application/json", "")
		if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || !strings.Contains(response.Body.String(), test.message) || strings.Contains(response.Body.String(), "database") {
			t.Fatalf("error=%v status/body=%d %s", test.err, response.Code, response.Body.String())
		}
	}
}

func TestAdminClaimListParsesFiltersAndPreservesProjectionOrder(t *testing.T) {
	first, second := claimSummaryFixture(t, 9223372036854775807), claimSummaryFixture(t, 8)
	companyID, employeeID := int64(91), int64(92)
	first.CompanyID, first.CreatedByUserID = &companyID, employeeID
	stub := &adminClaimServiceStub{listResult: ClaimPage{Items: []ClaimSummary{first, second}, Page: 2, Limit: 3, Total: 9223372036854775807}}
	request := httptest.NewRequest(http.MethodGet, "/admin/claims?page=2&limit=3&status=OPEN&order_number=FS-20260911-ZSEIGQ", nil)
	response := httptest.NewRecorder()
	NewHandler(stub).List(response, request)
	if response.Code != 200 || stub.listCalls != 1 || stub.listFilter.Page != 2 || stub.listFilter.Limit != 3 || stub.listFilter.Status == nil || *stub.listFilter.Status != ClaimStatusOpen || stub.listFilter.OrderNumber == nil || *stub.listFilter.OrderNumber != "FS-20260911-ZSEIGQ" {
		t.Fatalf("status/filter=%d %+v body=%s", response.Code, stub.listFilter, response.Body.String())
	}
	var body struct {
		Items []adminClaimSummaryDTO `json:"items"`
		Page  int                    `json:"page"`
		Limit int                    `json:"limit"`
		Total string                 `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != "9223372036854775807" || len(body.Items) != 2 || body.Items[0].Claim.ID != "9223372036854775807" || body.Items[1].Claim.ID != "8" || body.Items[0].Order.CompanyID == nil || *body.Items[0].Order.CompanyID != "91" || body.Items[0].Order.CreatedByUserID != "92" || body.Items[0].Item.OrderedQuantity != "10.000" {
		t.Fatalf("page=%+v", body)
	}
	defaults := &adminClaimServiceStub{listResult: ClaimPage{Items: []ClaimSummary{}, Page: 1, Limit: 40}}
	defaultResponse := httptest.NewRecorder()
	NewHandler(defaults).List(defaultResponse, httptest.NewRequest(http.MethodGet, "/admin/claims", nil))
	if defaultResponse.Code != 200 || defaults.listFilter.Page != 1 || defaults.listFilter.Limit != 40 {
		t.Fatalf("defaults=%+v status=%d", defaults.listFilter, defaultResponse.Code)
	}
}

func TestAdminClaimListRejectsInvalidQueryAndMapsErrors(t *testing.T) {
	for _, query := range []string{"unknown=1", "page=1&page=2", "page=", "page=01", "page=0", "page=-1", "page=1%20OR%201%3D1", "page=9223372036854775808", "limit=101", "limit=1%3BSELECT", "status=open", "status=PENDING", "status=UNION%20SELECT", "order_id=01", "order_id=1%20OR%201%3D1", "order_id=1%3BSELECT", "order_id=9223372036854775808", "order_number=", "order_number=FS-20260911-short", "order_number=FS-20260911-ZSEIGQ&order_number=FS-20260912-ABC123", "order_id=1&order_number=FS-20260911-ZSEIGQ"} {
		stub := &adminClaimServiceStub{}
		response := httptest.NewRecorder()
		NewHandler(stub).List(response, httptest.NewRequest(http.MethodGet, "/admin/claims?"+query, nil))
		if response.Code != 400 || stub.listCalls != 0 {
			t.Fatalf("query=%q status/calls=%d/%d", query, response.Code, stub.listCalls)
		}
	}
	for _, test := range []struct {
		err    error
		status int
		code   string
	}{{ErrInvalidClaimFilter, 400, "invalid_request"}, {errors.New("secret"), 500, "internal_error"}} {
		response := httptest.NewRecorder()
		NewHandler(&adminClaimServiceStub{listError: test.err}).List(response, httptest.NewRequest(http.MethodGet, "/admin/claims", nil))
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) || strings.Contains(response.Body.String(), "secret") {
			t.Fatalf("status/body=%d %s", response.Code, response.Body.String())
		}
	}
}

func TestAdminClaimDetailMapsHistoricalSnapshotsAndEvents(t *testing.T) {
	summary := claimSummaryFixture(t, 9223372036854775807)
	detailText, origin := "Détail historique", "CH"
	price, _ := orders.NewUnitPriceCents(125)
	vat, _ := orders.ParseVATRate("8.10")
	detail := ClaimDetail{Summary: summary, Item: ClaimOrderItemSnapshot{
		ProductReference: summary.ProductReference, ProductName: summary.ProductName,
		ProductDetail: &detailText, ProductOrigin: &origin, ProductUnit: "KG", OrderedQuantity: summary.OrderedQuantity,
		UnitPriceCents: price, VATRate: vat, LineHTExactCents: "1250.000", LineTotalCents: "1250",
	}, Events: []ClaimEvent{{ID: 9223372036854775806, ClaimID: summary.Claim.ID, EventType: ClaimEventCreated, CreatedByAdminUserID: 99, CreatedAt: summary.Claim.CreatedAt}}}
	stub := &adminClaimServiceStub{getResult: detail}
	request := httptest.NewRequest(http.MethodGet, "/admin/claims/9223372036854775807", nil)
	request.SetPathValue("id", "9223372036854775807")
	response := httptest.NewRecorder()
	NewHandler(stub).Get(response, request)
	if response.Code != 200 || stub.getID != 9223372036854775807 || !strings.Contains(response.Body.String(), `"unit_price_cents":125`) || !strings.Contains(response.Body.String(), `"vat_rate":"8.10"`) || !strings.Contains(response.Body.String(), `"event_type":"CREATED"`) || !strings.Contains(response.Body.String(), `"product_detail":"Détail historique"`) {
		t.Fatalf("status/id/body=%d/%d %s", response.Code, stub.getID, response.Body.String())
	}
	for _, id := range []string{"", "0", "01", "+1", "9223372036854775808"} {
		request := httptest.NewRequest(http.MethodGet, "/admin/claims/"+id, nil)
		request.SetPathValue("id", id)
		response := httptest.NewRecorder()
		NewHandler(&adminClaimServiceStub{}).Get(response, request)
		if response.Code != 400 {
			t.Fatalf("id=%q status=%d", id, response.Code)
		}
	}
	for _, test := range []struct {
		err    error
		status int
		code   string
	}{{ErrClaimNotFound, 404, "not_found"}, {errors.New("secret"), 500, "internal_error"}} {
		request := httptest.NewRequest(http.MethodGet, "/admin/claims/1", nil)
		request.SetPathValue("id", "1")
		response := httptest.NewRecorder()
		NewHandler(&adminClaimServiceStub{getError: test.err}).Get(response, request)
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) || strings.Contains(response.Body.String(), "secret") {
			t.Fatalf("status/body=%d %s", response.Code, response.Body.String())
		}
	}
}

func TestAdminClaimAcceptStrictTransportAndCommand(t *testing.T) {
	for _, test := range []struct {
		name, body string
		outcome    ClaimOutcomeType
		comment    *string
	}{
		{"credit note nil", `{"outcome":{"type":"CREDIT_NOTE"},"decision_comment":null}`, ClaimOutcomeCreditNote, nil},
		{"replacement empty", `{"outcome":{"type":"REPLACEMENT"},"decision_comment":""}`, ClaimOutcomeReplacement, stringPointer("")},
		{"spaces", `{"outcome":{"type":"CREDIT_NOTE"},"decision_comment":"   "}`, ClaimOutcomeCreditNote, stringPointer("   ")},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := &adminClaimServiceStub{acceptResult: adminClaimDecisionDetail(t, ClaimStatusAccepted, test.outcome, test.comment)}
			response := executeAdminClaimDecision(stub, "accept", test.body, "application/json", "", "9223372036854775807")
			if response.Code != http.StatusOK || stub.acceptCalls != 1 || stub.acceptCommand.AdminUserID != 812 ||
				stub.acceptCommand.ClaimID != 9223372036854775807 || stub.acceptCommand.OutcomeType != test.outcome ||
				!sameStringPointer(stub.acceptCommand.DecisionComment, test.comment) {
				t.Fatalf("status/calls/command=%d/%d/%+v body=%s", response.Code, stub.acceptCalls, stub.acceptCommand, response.Body.String())
			}
			if response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" ||
				!strings.Contains(response.Body.String(), `"type":"`+string(test.outcome)+`"`) ||
				!strings.Contains(response.Body.String(), `"claim_id":"9223372036854775807"`) {
				t.Fatalf("headers/body=%v %s", response.Header(), response.Body.String())
			}
		})
	}
}

func TestAdminClaimAcceptRejectsInvalidRequests(t *testing.T) {
	valid := `{"outcome":{"type":"CREDIT_NOTE"}}`
	tests := []struct {
		name, body, contentType, query, id string
		status                             int
	}{
		{"empty", "", "application/json", "", "1", 400},
		{"malformed", `{`, "application/json", "", "1", 400},
		{"non object", `[]`, "application/json", "", "1", 400},
		{"unknown root", `{"outcome":{"type":"CREDIT_NOTE"},"status":"OPEN"}`, "application/json", "", "1", 400},
		{"duplicate root", `{"outcome":{"type":"CREDIT_NOTE"},"outcome":{"type":"REPLACEMENT"}}`, "application/json", "", "1", 400},
		{"trailing", valid + `{}`, "application/json", "", "1", 400},
		{"outcome absent", `{}`, "application/json", "", "1", 400},
		{"outcome null", `{"outcome":null}`, "application/json", "", "1", 400},
		{"outcome array", `{"outcome":[]}`, "application/json", "", "1", 400},
		{"outcome scalar", `{"outcome":"CREDIT_NOTE"}`, "application/json", "", "1", 400},
		{"outcome unknown", `{"outcome":{"type":"CREDIT_NOTE","amount":1}}`, "application/json", "", "1", 400},
		{"duplicate type", `{"outcome":{"type":"CREDIT_NOTE","type":"REPLACEMENT"}}`, "application/json", "", "1", 400},
		{"type absent", `{"outcome":{}}`, "application/json", "", "1", 400},
		{"invalid utf8", string([]byte{'{', 0xff, '}'}), "application/json", "", "1", 400},
		{"missing content type", valid, "", "", "1", 415},
		{"query", valid, "application/json", "x=1", "1", 400},
		{"id", valid, "application/json", "", "01", 400},
	}
	tooLarge := `{"outcome":{"type":"CREDIT_NOTE"},"decision_comment":"` + strings.Repeat("x", maxAdminClaimBody) + `"}`
	if response := executeAdminClaimDecision(&adminClaimServiceStub{}, "accept", tooLarge, "application/json", "", "1"); response.Code != 413 {
		t.Fatalf("large status=%d", response.Code)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := &adminClaimServiceStub{}
			response := executeAdminClaimDecision(stub, "accept", test.body, test.contentType, test.query, test.id)
			if response.Code != test.status || stub.acceptCalls != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, stub.acceptCalls, response.Body.String())
			}
		})
	}
	for _, outcome := range []string{"REFUND", "DISCOUNT", "OTHER"} {
		stub := &adminClaimServiceStub{acceptError: ErrInvalidOutcome}
		response := executeAdminClaimDecision(stub, "accept", `{"outcome":{"type":"`+outcome+`"}}`, "application/json", "", "1")
		if response.Code != 400 || stub.acceptCalls != 1 || !strings.Contains(response.Body.String(), `"code":"invalid_outcome"`) {
			t.Fatalf("outcome=%q status/calls/body=%d/%d/%s", outcome, response.Code, stub.acceptCalls, response.Body.String())
		}
	}
}

func TestAdminClaimRefuseStrictTransportAndCommand(t *testing.T) {
	for _, test := range []struct {
		name, body string
		comment    *string
	}{{"empty object", `{}`, nil}, {"null", `{"decision_comment":null}`, nil},
		{"empty", `{"decision_comment":""}`, stringPointer("")}, {"spaces", `{"decision_comment":"   "}`, stringPointer("   ")},
		{"comment", `{"decision_comment":"Refus motivé"}`, stringPointer("Refus motivé")}} {
		t.Run(test.name, func(t *testing.T) {
			stub := &adminClaimServiceStub{refuseResult: adminClaimDecisionDetail(t, ClaimStatusRefused, "", test.comment)}
			response := executeAdminClaimDecision(stub, "refuse", test.body, "application/json", "", "9223372036854775807")
			if response.Code != 200 || stub.refuseCalls != 1 || stub.refuseCommand.AdminUserID != 812 ||
				stub.refuseCommand.ClaimID != 9223372036854775807 || !sameStringPointer(stub.refuseCommand.DecisionComment, test.comment) ||
				!strings.Contains(response.Body.String(), `"outcome":null`) {
				t.Fatalf("status/calls/command/body=%d/%d/%+v/%s", response.Code, stub.refuseCalls, stub.refuseCommand, response.Body.String())
			}
		})
	}
	for _, test := range []struct{ name, body, query, id string }{
		{"empty body", ``, "", "1"}, {"malformed", `{`, "", "1"}, {"non object", `[]`, "", "1"},
		{"unknown", `{"outcome":null}`, "", "1"}, {"duplicate", `{"decision_comment":"a","decision_comment":"b"}`, "", "1"},
		{"trailing", `{}{}`, "", "1"},
		{"query", `{}`, "x=1", "1"}, {"id", `{}`, "", "0"},
	} {
		stub := &adminClaimServiceStub{}
		response := executeAdminClaimDecision(stub, "refuse", test.body, "application/json", test.query, test.id)
		if response.Code != 400 || stub.refuseCalls != 0 {
			t.Fatalf("case=%s status/calls=%d/%d", test.name, response.Code, stub.refuseCalls)
		}
	}
}

func TestAdminClaimDecisionMapsServiceErrors(t *testing.T) {
	tests := []struct {
		err           error
		status        int
		code, message string
	}{
		{ErrClaimAlreadyResolved, 409, "claim_already_resolved", "Cette réclamation a déjà été traitée."},
		{ErrCreditNoteAmountTooSmall, 409, "credit_note_amount_too_small", "Le montant de cette réclamation est insuffisant pour créer un avoir."},
		{ErrInvalidOutcome, 400, "invalid_outcome", "Résolution de réclamation invalide."},
		{ErrInvalidDecisionComment, 400, "invalid_decision_comment", "Commentaire de décision invalide."},
		{ErrClaimNotFound, 404, "not_found", "Ressource introuvable."},
		{ErrAdminNotAllowed, 403, "forbidden", "Accès interdit."},
		{errors.New("secret database detail"), 500, "internal_error", "Une erreur interne est survenue."},
	}
	for _, endpoint := range []string{"accept", "refuse"} {
		for _, test := range tests {
			stub := &adminClaimServiceStub{}
			body := `{}`
			if endpoint == "accept" {
				stub.acceptError = test.err
				body = `{"outcome":{"type":"CREDIT_NOTE"}}`
			} else {
				stub.refuseError = test.err
			}
			response := executeAdminClaimDecision(stub, endpoint, body, "application/json", "", "1")
			if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) ||
				!strings.Contains(response.Body.String(), test.message) || strings.Contains(response.Body.String(), "database") {
				t.Fatalf("endpoint/error/status/body=%s/%v/%d/%s", endpoint, test.err, response.Code, response.Body.String())
			}
		}
	}
}

func TestAdminClaimDetailMapsNullableAndTerminalOutcomes(t *testing.T) {
	for _, test := range []struct {
		status  ClaimStatus
		outcome ClaimOutcomeType
		want    string
	}{{ClaimStatusOpen, "", `"outcome":null`}, {ClaimStatusRefused, "", `"outcome":null`},
		{ClaimStatusAccepted, ClaimOutcomeCreditNote, `"type":"CREDIT_NOTE"`},
		{ClaimStatusAccepted, ClaimOutcomeReplacement, `"type":"REPLACEMENT"`}} {
		detail := adminClaimDecisionDetail(t, test.status, test.outcome, nil)
		stub := &adminClaimServiceStub{getResult: detail}
		request := httptest.NewRequest(http.MethodGet, "/admin/claims/9223372036854775807", nil)
		request.SetPathValue("id", "9223372036854775807")
		response := httptest.NewRecorder()
		NewHandler(stub).Get(response, request)
		if response.Code != 200 || !strings.Contains(response.Body.String(), test.want) {
			t.Fatalf("status/outcome/body=%d/%s/%s", response.Code, test.outcome, response.Body.String())
		}
		if outcomeType := test.outcome; (outcomeType == ClaimOutcomeCreditNote) !=
			!strings.Contains(response.Body.String(), `"credit_note":null`) {
			t.Fatalf("Credit Note nullability/outcome/body=%s/%s", outcomeType, response.Body.String())
		}
		if outcomeType := test.outcome; (outcomeType == ClaimOutcomeReplacement) !=
			!strings.Contains(response.Body.String(), `"replacement":null`) {
			t.Fatalf("Replacement nullability/outcome/body=%s/%s", outcomeType, response.Body.String())
		}
		if test.outcome != "" && (!strings.Contains(response.Body.String(), `"id":"9223372036854775806"`) ||
			!strings.Contains(response.Body.String(), `"created_at":"2026-09-15T12:00:00.000000123Z"`)) {
			t.Fatalf("64-bit outcome/body=%s", response.Body.String())
		}
	}
}

func TestAdminClaimDetailMapsExactCreditNoteOwnershipAndValues(t *testing.T) {
	amount := mustAdminClaimCents(t, "999999999999999999999")
	stamp := time.Date(2026, 9, 15, 12, 0, 0, 123, time.FixedZone("test", 2*60*60))
	for _, test := range []struct {
		name         string
		ownerUser    *int64
		ownerCompany *int64
	}{
		{name: "Individual", ownerUser: int64Pointer(9223372036854775803)},
		{name: "Company principal", ownerCompany: int64Pointer(9223372036854775802)},
		{name: "Employee-created Company", ownerCompany: int64Pointer(9223372036854775802)},
	} {
		t.Run(test.name, func(t *testing.T) {
			detail := adminClaimDecisionDetail(t, ClaimStatusAccepted, ClaimOutcomeCreditNote, nil)
			detail.CreditNote = &CreditNote{
				ID: 9223372036854775805, ClaimOutcomeID: 9223372036854775806,
				SourceInvoiceID: 9223372036854775804, OwnerUserID: test.ownerUser,
				OwnerCompanyID: test.ownerCompany, InitialAmount: amount, RemainingAmount: amount,
				CreatedByAdminUserID: 812, CreatedAt: stamp,
			}
			mapped := toAdminClaimDetailDTO(detail)
			if mapped.CreditNote == nil || mapped.CreditNote.ID != "9223372036854775805" ||
				mapped.CreditNote.ClaimOutcomeID != "9223372036854775806" ||
				mapped.CreditNote.SourceInvoiceID != "9223372036854775804" ||
				mapped.CreditNote.InitialAmount != "999999999999999999999" ||
				mapped.CreditNote.RemainingAmount != "999999999999999999999" ||
				mapped.CreditNote.CreatedByAdminUserID != "812" ||
				mapped.CreditNote.CreatedAt != "2026-09-15T10:00:00.000000123Z" ||
				!sameStringPointer(mapped.CreditNote.OwnerUserID, formatAdminClaimID(test.ownerUser)) ||
				!sameStringPointer(mapped.CreditNote.OwnerCompanyID, formatAdminClaimID(test.ownerCompany)) {
				t.Fatalf("mapped Credit Note=%+v", mapped.CreditNote)
			}
		})
	}
}

func TestAdminClaimDetailMapsReplacementLifecycle(t *testing.T) {
	for _, status := range []ReplacementStatus{ReplacementStatusPending, ReplacementStatusPrepared, ReplacementStatusDelivered} {
		t.Run(string(status), func(t *testing.T) {
			detail := adminClaimReplacementDetail(t, status)
			mapped := toAdminClaimDetailDTO(detail)
			if mapped.Replacement == nil || mapped.CreditNote != nil || mapped.Replacement.ID != "9223372036854775805" ||
				mapped.Replacement.ClaimOutcomeID != "9223372036854775806" || mapped.Replacement.ProductID == nil ||
				*mapped.Replacement.ProductID != "9223372036854775804" || mapped.Replacement.Quantity != "2.500" ||
				mapped.Replacement.Status != string(status) || mapped.Replacement.CreatedByAdminUserID != "812" ||
				mapped.Replacement.CreatedAt != "2026-09-15T10:00:00.000000123Z" {
				t.Fatalf("mapped Replacement=%+v", mapped.Replacement)
			}
			wantEvents := 1
			if status == ReplacementStatusPrepared {
				wantEvents = 2
			}
			if status == ReplacementStatusDelivered {
				wantEvents = 3
			}
			if len(mapped.Replacement.Events) != wantEvents || mapped.Replacement.Events[0].ID != "9223372036854775803" ||
				mapped.Replacement.Events[0].ReplacementID != "9223372036854775805" || mapped.Replacement.Events[0].AdminUserID != "812" {
				t.Fatalf("events=%+v", mapped.Replacement.Events)
			}
			if status == ReplacementStatusPending && (mapped.Replacement.PlannedDeliveryDate != nil || mapped.Replacement.PreparedAt != nil || mapped.Replacement.DeliveredAt != nil) {
				t.Fatalf("pending dates=%+v", mapped.Replacement)
			}
			if status != ReplacementStatusPending && (mapped.Replacement.PlannedDeliveryDate == nil || *mapped.Replacement.PlannedDeliveryDate != "2026-09-18" || mapped.Replacement.PreparedAt == nil) {
				t.Fatalf("prepared dates=%+v", mapped.Replacement)
			}
			if status == ReplacementStatusDelivered && mapped.Replacement.DeliveredAt == nil {
				t.Fatalf("delivered dates=%+v", mapped.Replacement)
			}
		})
	}
	detail := adminClaimReplacementDetail(t, ReplacementStatusDelivered)
	detail.Replacement.ProductID = nil
	if mapped := toAdminClaimDetailDTO(detail); mapped.Replacement == nil || mapped.Replacement.ProductID != nil {
		t.Fatalf("deleted product mapping=%+v", mapped.Replacement)
	}
}

func TestAdminReplacementMutationsUseAuthenticatedAdminAndReturnDetail(t *testing.T) {
	for _, endpoint := range []string{"prepare", "deliver"} {
		t.Run(endpoint, func(t *testing.T) {
			detail := adminClaimReplacementDetail(t, ReplacementStatusPrepared)
			stub := &adminClaimServiceStub{prepareResult: detail, deliverResult: detail}
			response := executeAdminReplacementMutation(stub, endpoint, `{}`, "application/json", "", "9223372036854775807")
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status/headers/body=%d %v %s", response.Code, response.Header(), response.Body.String())
			}
			if endpoint == "prepare" {
				if stub.prepareCalls != 1 || stub.prepareCommand != (PrepareReplacementCommand{AdminUserID: 812, ReplacementID: 9223372036854775807}) || stub.deliverCalls != 0 {
					t.Fatalf("stub=%+v", stub)
				}
			} else if stub.deliverCalls != 1 || stub.deliverCommand != (DeliverReplacementCommand{AdminUserID: 812, ReplacementID: 9223372036854775807}) || stub.prepareCalls != 0 {
				t.Fatalf("stub=%+v", stub)
			}
			if !strings.Contains(response.Body.String(), `"replacement":{"id":"9223372036854775805"`) {
				t.Fatalf("body=%s", response.Body.String())
			}
		})
	}
}

func TestAdminReplacementMutationsRejectInvalidTransport(t *testing.T) {
	for _, endpoint := range []string{"prepare", "deliver"} {
		for _, test := range []struct {
			name, body, contentType, query, id string
			status                             int
		}{
			{"empty", "", "application/json", "", "1", 400}, {"malformed", `{`, "application/json", "", "1", 400},
			{"invalid utf8", string([]byte{'{', 0xff, '}'}), "application/json", "", "1", 400}, {"non object", `[]`, "application/json", "", "1", 400},
			{"unknown", `{"quantity":"1"}`, "application/json", "", "1", 400}, {"duplicate", `{"x":1,"x":2}`, "application/json", "", "1", 400},
			{"trailing", `{} {}`, "application/json", "", "1", 400}, {"content type", `{}`, "text/plain", "", "1", 415},
			{"query", `{}`, "application/json", "x=1", "1", 400}, {"id", `{}`, "application/json", "", "01", 400},
		} {
			t.Run(endpoint+"/"+test.name, func(t *testing.T) {
				stub := &adminClaimServiceStub{}
				response := executeAdminReplacementMutation(stub, endpoint, test.body, test.contentType, test.query, test.id)
				if response.Code != test.status || stub.prepareCalls+stub.deliverCalls != 0 {
					t.Fatalf("status/calls/body=%d/%d/%s", response.Code, stub.prepareCalls+stub.deliverCalls, response.Body.String())
				}
			})
		}
		tooLarge := `{` + strings.Repeat(" ", maxAdminClaimBody) + `}`
		stub := &adminClaimServiceStub{}
		if response := executeAdminReplacementMutation(stub, endpoint, tooLarge, "application/json", "", "1"); response.Code != http.StatusRequestEntityTooLarge || stub.prepareCalls+stub.deliverCalls != 0 {
			t.Fatalf("%s large status/calls=%d/%d", endpoint, response.Code, stub.prepareCalls+stub.deliverCalls)
		}
	}
}

func TestAdminReplacementMutationsMapServiceErrors(t *testing.T) {
	for _, test := range []struct {
		err           error
		status        int
		code, message string
	}{
		{ErrReplacementNotFound, 404, "replacement_not_found", "Remplacement introuvable."},
		{ErrInvalidReplacementTransition, 409, "invalid_replacement_transition", "Ce remplacement ne peut pas effectuer cette transition."},
		{ErrReplacementInsufficientStock, 409, "replacement_insufficient_stock", "Stock insuffisant pour préparer ce remplacement."},
		{ErrAdminNotAllowed, 403, "forbidden", "Accès interdit."},
		{errors.New("secret SQL"), 500, "internal_error", "Une erreur interne est survenue."},
	} {
		for _, endpoint := range []string{"prepare", "deliver"} {
			stub := &adminClaimServiceStub{prepareError: test.err, deliverError: test.err}
			response := executeAdminReplacementMutation(stub, endpoint, `{}`, "application/json", "", "1")
			if response.Code != test.status || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`) || !strings.Contains(response.Body.String(), test.message) || strings.Contains(response.Body.String(), "secret") {
				t.Fatalf("%s/%v: %d %s", endpoint, test.err, response.Code, response.Body.String())
			}
		}
	}
}

func claimSummaryFixture(t *testing.T, id int64) ClaimSummary {
	t.Helper()
	claimed, _ := orders.ParseQuantity("2.500")
	ordered, _ := orders.ParseQuantity("10")
	now := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	number, name, email := "C-19", "Client", "client@example.invalid"
	return ClaimSummary{
		Claim:       Claim{ID: id, OrderID: 19, OrderItemID: 27, Reason: ClaimReasonQualityProblem, Status: ClaimStatusOpen, ClaimedQuantity: claimed, CreatedByAdminUserID: 99, CreatedAt: now, UpdatedAt: now},
		OrderNumber: "FS-2026-19", CustomerUserID: 44, CreatedByUserID: 44,
		CustomerNumber: &number, CustomerName: &name, CustomerEmail: &email,
		ProductReference: "P-27", ProductName: "Produit historique", ProductUnit: "KG", OrderedQuantity: ordered,
	}
}

func mustAdminClaimQuantity(t *testing.T, value string) orders.Quantity {
	t.Helper()
	quantity, err := orders.ParseQuantity(value)
	if err != nil {
		t.Fatal(err)
	}
	return quantity
}

func mustAdminClaimCents(t *testing.T, value string) orders.Cents {
	t.Helper()
	amount, err := orders.ParseCents(value)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func executeAdminClaimCreate(stub *adminClaimServiceStub, body, contentType, query string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/admin/claims?"+query, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	middleware := auth.RequireAuthentication(adminClaimIdentityValidator{sessions.Identity{UserID: 812, Role: "ADMIN"}}, auth.CookieConfig{LocalHTTP: true})
	middleware(http.HandlerFunc(NewHandler(stub).Create)).ServeHTTP(response, withAdminClaimCookie(request))
	return response
}

func executeAdminClaimDecision(stub *adminClaimServiceStub, endpoint, body, contentType, query, id string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/admin/claims/"+id+"/"+endpoint+"?"+query, strings.NewReader(body))
	request.SetPathValue("id", id)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	middleware := auth.RequireAuthentication(adminClaimIdentityValidator{sessions.Identity{UserID: 812, Role: "ADMIN"}}, auth.CookieConfig{LocalHTTP: true})
	handler := NewHandler(stub)
	if endpoint == "accept" {
		middleware(http.HandlerFunc(handler.Accept)).ServeHTTP(response, withAdminClaimCookie(request))
	} else {
		middleware(http.HandlerFunc(handler.Refuse)).ServeHTTP(response, withAdminClaimCookie(request))
	}
	return response
}

func executeAdminReplacementMutation(stub *adminClaimServiceStub, endpoint, body, contentType, query, id string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/admin/replacements/"+id+"/"+endpoint+"?"+query, strings.NewReader(body))
	request.SetPathValue("id", id)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	middleware := auth.RequireAuthentication(adminClaimIdentityValidator{sessions.Identity{UserID: 812, Role: "ADMIN"}}, auth.CookieConfig{LocalHTTP: true})
	handler := NewHandler(stub)
	if endpoint == "prepare" {
		middleware(http.HandlerFunc(handler.PrepareReplacement)).ServeHTTP(response, withAdminClaimCookie(request))
	} else {
		middleware(http.HandlerFunc(handler.DeliverReplacement)).ServeHTTP(response, withAdminClaimCookie(request))
	}
	return response
}

func adminClaimReplacementDetail(t *testing.T, status ReplacementStatus) ClaimDetail {
	t.Helper()
	detail := adminClaimDecisionDetail(t, ClaimStatusAccepted, ClaimOutcomeReplacement, nil)
	detail.Item.ProductReference, detail.Item.ProductName, detail.Item.ProductUnit = "P-27", "Produit historique", "KG"
	quantity := mustAdminClaimQuantity(t, "2.500")
	productID := int64(9223372036854775804)
	created := time.Date(2026, 9, 15, 12, 0, 0, 123, time.FixedZone("CEST", 2*60*60))
	replacement := &Replacement{ID: 9223372036854775805, ClaimOutcomeID: detail.Outcome.ID, ProductID: &productID,
		ProductReference: "P-27", ProductName: "Produit historique", ProductUnit: "KG", Quantity: quantity,
		DeliveryAddress: "Rue 1", DeliveryPostalCode: "1000", DeliveryLocality: "Lausanne", DeliveryCountry: "CH",
		Status: status, CreatedByAdminUserID: 812, CreatedAt: created, UpdatedAt: created,
		Events: []ReplacementEvent{{ID: 9223372036854775803, ReplacementID: 9223372036854775805, EventType: ReplacementEventCreated, AdminUserID: 812, CreatedAt: created}},
	}
	if status == ReplacementStatusPrepared || status == ReplacementStatusDelivered {
		planned := time.Date(2026, 9, 18, 0, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
		prepared := created.Add(time.Hour)
		replacement.PlannedDeliveryDate, replacement.PreparedByAdminUserID, replacement.PreparedAt = &planned, int64Pointer(813), &prepared
		replacement.UpdatedAt = prepared
		replacement.Events = append(replacement.Events, ReplacementEvent{ID: 9223372036854775802, ReplacementID: replacement.ID, EventType: ReplacementEventPrepared, AdminUserID: 813, CreatedAt: prepared})
	}
	if status == ReplacementStatusDelivered {
		delivered := created.Add(2 * time.Hour)
		replacement.DeliveredByAdminUserID, replacement.DeliveredAt, replacement.UpdatedAt = int64Pointer(814), &delivered, delivered
		replacement.Events = append(replacement.Events, ReplacementEvent{ID: 9223372036854775801, ReplacementID: replacement.ID, EventType: ReplacementEventDelivered, AdminUserID: 814, CreatedAt: delivered})
	}
	detail.Replacement = replacement
	return detail
}

func adminClaimDecisionDetail(t *testing.T, status ClaimStatus, outcomeType ClaimOutcomeType, comment *string) ClaimDetail {
	t.Helper()
	summary := claimSummaryFixture(t, 9223372036854775807)
	summary.Claim.Status = status
	stamp := time.Date(2026, 9, 15, 12, 0, 0, 123, time.UTC)
	if status != ClaimStatusOpen {
		adminID := int64(812)
		summary.Claim.ResolvedAt = &stamp
		summary.Claim.ResolvedByAdminUserID = &adminID
		summary.Claim.UpdatedAt = stamp
		summary.Claim.DecisionComment = comment
	}
	detail := ClaimDetail{Summary: summary, Events: []ClaimEvent{}}
	if outcomeType != "" {
		detail.Outcome = &ClaimOutcome{ID: 9223372036854775806, ClaimID: summary.Claim.ID,
			OutcomeType: outcomeType, CreatedAt: stamp, CreatedByAdminUserID: 812}
		if outcomeType == ClaimOutcomeCreditNote {
			ownerID := int64(44)
			amount := mustAdminClaimCents(t, "338")
			detail.CreditNote = &CreditNote{ID: 9223372036854775805, ClaimOutcomeID: detail.Outcome.ID,
				SourceInvoiceID: 9223372036854775804, OwnerUserID: &ownerID,
				InitialAmount: amount, RemainingAmount: amount, CreatedByAdminUserID: 812, CreatedAt: stamp}
		} else if outcomeType == ClaimOutcomeReplacement {
			productID := int64(9223372036854775804)
			detail.Replacement = &Replacement{
				ID: 9223372036854775805, ClaimOutcomeID: detail.Outcome.ID, ProductID: &productID,
				ProductReference: summary.ProductReference, ProductName: summary.ProductName, ProductUnit: summary.ProductUnit,
				Quantity: summary.Claim.ClaimedQuantity, DeliveryAddress: "Rue 1", DeliveryPostalCode: "1000",
				DeliveryLocality: "Lausanne", DeliveryCountry: "CH", Status: ReplacementStatusPending,
				CreatedByAdminUserID: 812, CreatedAt: stamp, UpdatedAt: stamp,
				Events: []ReplacementEvent{{ID: 9223372036854775803, ReplacementID: 9223372036854775805,
					EventType: ReplacementEventCreated, AdminUserID: 812, CreatedAt: stamp}},
			}
		}
	}
	return detail
}

func stringPointer(value string) *string { return &value }
func int64Pointer(value int64) *int64    { return &value }
func sameStringPointer(first, second *string) bool {
	return first == nil && second == nil || first != nil && second != nil && *first == *second
}

func withAdminClaimCookie(request *http.Request) *http.Request {
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	return request
}
