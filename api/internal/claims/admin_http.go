package claims

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/sessions"
)

const maxAdminClaimBody = 16 * 1024

type AdminClaimService interface {
	CreateClaim(context.Context, CreateClaimCommand) (Claim, error)
	ListClaims(context.Context, ClaimFilter) (ClaimPage, error)
	GetClaim(context.Context, int64) (ClaimDetail, error)
	AcceptClaim(context.Context, AcceptClaimCommand) (ClaimDetail, error)
	RefuseClaim(context.Context, RefuseClaimCommand) (ClaimDetail, error)
	PrepareReplacement(context.Context, PrepareReplacementCommand) (ClaimDetail, error)
	DeliverReplacement(context.Context, DeliverReplacementCommand) (ClaimDetail, error)
}

type Handler struct{ service AdminClaimService }

func NewHandler(service AdminClaimService) *Handler { return &Handler{service: service} }

type adminCreateClaimRequest struct {
	OrderID         string  `json:"order_id"`
	OrderItemID     string  `json:"order_item_id"`
	ClaimedQuantity string  `json:"claimed_quantity"`
	Reason          string  `json:"reason"`
	Description     *string `json:"description"`
}

type adminAcceptClaimRequest struct {
	Outcome         *adminClaimOutcomeRequest `json:"outcome"`
	DecisionComment *string                   `json:"decision_comment"`
}

type adminClaimOutcomeRequest struct {
	Type string `json:"type"`
}

type adminRefuseClaimRequest struct {
	DecisionComment *string `json:"decision_comment"`
}

type adminClaimDTO struct {
	ID                    string  `json:"id"`
	OrderID               string  `json:"order_id"`
	OrderItemID           string  `json:"order_item_id"`
	Reason                string  `json:"reason"`
	Description           *string `json:"description"`
	Status                string  `json:"status"`
	ClaimedQuantity       string  `json:"claimed_quantity"`
	CreatedByAdminUserID  string  `json:"created_by_admin_user_id"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
	ResolvedAt            *string `json:"resolved_at"`
	ResolvedByAdminUserID *string `json:"resolved_by_admin_user_id"`
	DecisionComment       *string `json:"decision_comment"`
}

type adminClaimOrderDTO struct {
	Number          string  `json:"number"`
	CustomerUserID  string  `json:"customer_user_id"`
	CompanyID       *string `json:"company_id"`
	CreatedByUserID string  `json:"created_by_user_id"`
	CustomerNumber  *string `json:"customer_number"`
	CustomerName    *string `json:"customer_name"`
	CustomerEmail   *string `json:"customer_email"`
	CustomerPhone   *string `json:"customer_phone"`
}

type adminClaimSummaryItemDTO struct {
	ProductReference string `json:"product_reference"`
	ProductName      string `json:"product_name"`
	ProductUnit      string `json:"product_unit"`
	OrderedQuantity  string `json:"ordered_quantity"`
}

type adminClaimDetailItemDTO struct {
	ProductReference string  `json:"product_reference"`
	ProductName      string  `json:"product_name"`
	ProductDetail    *string `json:"product_detail"`
	ProductOrigin    *string `json:"product_origin"`
	ProductUnit      string  `json:"product_unit"`
	OrderedQuantity  string  `json:"ordered_quantity"`
	UnitPriceCents   int32   `json:"unit_price_cents"`
	VATRate          string  `json:"vat_rate"`
	LineHTExactCents string  `json:"line_ht_exact_cents"`
	LineTotalCents   string  `json:"line_total_cents"`
}

type adminClaimSummaryDTO struct {
	Claim adminClaimDTO            `json:"claim"`
	Order adminClaimOrderDTO       `json:"order"`
	Item  adminClaimSummaryItemDTO `json:"item"`
}

type adminClaimsPageDTO struct {
	Items []adminClaimSummaryDTO `json:"items"`
	Page  int                    `json:"page"`
	Limit int                    `json:"limit"`
	Total string                 `json:"total"`
}

type adminClaimEventDTO struct {
	ID                   string `json:"id"`
	ClaimID              string `json:"claim_id"`
	EventType            string `json:"event_type"`
	CreatedByAdminUserID string `json:"created_by_admin_user_id"`
	CreatedAt            string `json:"created_at"`
}

type adminClaimOutcomeDTO struct {
	ID                   string `json:"id"`
	ClaimID              string `json:"claim_id"`
	Type                 string `json:"type"`
	CreatedByAdminUserID string `json:"created_by_admin_user_id"`
	CreatedAt            string `json:"created_at"`
}

type adminClaimCreditNoteDTO struct {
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

type adminReplacementEventDTO struct {
	ID            string `json:"id"`
	ReplacementID string `json:"replacement_id"`
	EventType     string `json:"event_type"`
	AdminUserID   string `json:"admin_user_id"`
	CreatedAt     string `json:"created_at"`
}

type adminClaimReplacementDTO struct {
	ID                     string                     `json:"id"`
	ClaimOutcomeID         string                     `json:"claim_outcome_id"`
	ProductID              *string                    `json:"product_id"`
	ProductReference       string                     `json:"product_reference"`
	ProductName            string                     `json:"product_name"`
	ProductUnit            string                     `json:"product_unit"`
	Quantity               string                     `json:"quantity"`
	DeliveryAddress        string                     `json:"delivery_address"`
	DeliveryPostalCode     string                     `json:"delivery_postal_code"`
	DeliveryLocality       string                     `json:"delivery_locality"`
	DeliveryCountry        string                     `json:"delivery_country"`
	Status                 string                     `json:"status"`
	PlannedDeliveryDate    *string                    `json:"planned_delivery_date"`
	CreatedByAdminUserID   string                     `json:"created_by_admin_user_id"`
	CreatedAt              string                     `json:"created_at"`
	UpdatedAt              string                     `json:"updated_at"`
	PreparedByAdminUserID  *string                    `json:"prepared_by_admin_user_id"`
	PreparedAt             *string                    `json:"prepared_at"`
	DeliveredByAdminUserID *string                    `json:"delivered_by_admin_user_id"`
	DeliveredAt            *string                    `json:"delivered_at"`
	Events                 []adminReplacementEventDTO `json:"events"`
}

type adminClaimDetailDTO struct {
	Claim       adminClaimDTO             `json:"claim"`
	Order       adminClaimOrderDTO        `json:"order"`
	Item        adminClaimDetailItemDTO   `json:"item"`
	Events      []adminClaimEventDTO      `json:"events"`
	Outcome     *adminClaimOutcomeDTO     `json:"outcome"`
	CreditNote  *adminClaimCreditNoteDTO  `json:"credit_note"`
	Replacement *adminClaimReplacementDTO `json:"replacement"`
}

func (handler *Handler) Create(w http.ResponseWriter, r *http.Request) {
	setAdminClaimJSONHeaders(w)
	if r.URL.RawQuery != "" {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	var request adminCreateClaimRequest
	if !decodeAdminClaimJSON(w, r, &request, map[string]bool{
		"order_id": true, "order_item_id": true, "claimed_quantity": true, "reason": true, "description": true,
	}) {
		return
	}
	orderID, ok := parseCanonicalPositiveInt64(request.OrderID)
	if !ok {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	orderItemID, ok := parseCanonicalPositiveInt64(request.OrderItemID)
	if !ok {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.service == nil {
		writeAdminClaimError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	created, err := handler.service.CreateClaim(r.Context(), CreateClaimCommand{
		AdminUserID: identity.UserID, OrderID: orderID, OrderItemID: orderItemID,
		ClaimedQuantity: request.ClaimedQuantity, Reason: ClaimReason(request.Reason), Description: request.Description,
	})
	if err != nil {
		writeAdminClaimServiceError(w, err)
		return
	}
	writeAdminClaimJSON(w, http.StatusCreated, toAdminClaimDTO(created))
}

func (handler *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	setAdminClaimJSONHeaders(w)
	claimID, identity, ok := handler.parseDecisionContext(w, r)
	if !ok {
		return
	}
	var request adminAcceptClaimRequest
	if !decodeAdminClaimJSON(w, r, &request, map[string]bool{"outcome": true, "decision_comment": true}) {
		return
	}
	if request.Outcome == nil || request.Outcome.Type == "" {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	detail, err := handler.service.AcceptClaim(r.Context(), AcceptClaimCommand{
		AdminUserID: identity.UserID, ClaimID: claimID, OutcomeType: ClaimOutcomeType(request.Outcome.Type),
		DecisionComment: request.DecisionComment,
	})
	if err != nil {
		writeAdminClaimServiceError(w, err)
		return
	}
	writeAdminClaimJSON(w, http.StatusOK, toAdminClaimDetailDTO(detail))
}

func (handler *Handler) Refuse(w http.ResponseWriter, r *http.Request) {
	setAdminClaimJSONHeaders(w)
	claimID, identity, ok := handler.parseDecisionContext(w, r)
	if !ok {
		return
	}
	var request adminRefuseClaimRequest
	if !decodeAdminClaimJSON(w, r, &request, map[string]bool{"decision_comment": true}) {
		return
	}
	detail, err := handler.service.RefuseClaim(r.Context(), RefuseClaimCommand{
		AdminUserID: identity.UserID, ClaimID: claimID, DecisionComment: request.DecisionComment,
	})
	if err != nil {
		writeAdminClaimServiceError(w, err)
		return
	}
	writeAdminClaimJSON(w, http.StatusOK, toAdminClaimDetailDTO(detail))
}

func (handler *Handler) PrepareReplacement(w http.ResponseWriter, r *http.Request) {
	handler.mutateReplacement(w, r, true)
}

func (handler *Handler) DeliverReplacement(w http.ResponseWriter, r *http.Request) {
	handler.mutateReplacement(w, r, false)
}

func (handler *Handler) mutateReplacement(w http.ResponseWriter, r *http.Request, prepare bool) {
	setAdminClaimJSONHeaders(w)
	replacementID, identity, ok := handler.parseReplacementContext(w, r)
	if !ok {
		return
	}
	var request struct{}
	if !decodeAdminClaimJSON(w, r, &request, map[string]bool{}) {
		return
	}
	var detail ClaimDetail
	var err error
	if prepare {
		detail, err = handler.service.PrepareReplacement(r.Context(), PrepareReplacementCommand{
			AdminUserID: identity.UserID, ReplacementID: replacementID,
		})
	} else {
		detail, err = handler.service.DeliverReplacement(r.Context(), DeliverReplacementCommand{
			AdminUserID: identity.UserID, ReplacementID: replacementID,
		})
	}
	if err != nil {
		writeAdminClaimServiceError(w, err)
		return
	}
	writeAdminClaimJSON(w, http.StatusOK, toAdminClaimDetailDTO(detail))
}

func (handler *Handler) parseReplacementContext(w http.ResponseWriter, r *http.Request) (int64, sessions.Identity, bool) {
	if r.URL.RawQuery != "" {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return 0, sessions.Identity{}, false
	}
	replacementID, ok := parseCanonicalPositiveInt64(r.PathValue("id"))
	if !ok {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return 0, sessions.Identity{}, false
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.service == nil {
		writeAdminClaimError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return 0, sessions.Identity{}, false
	}
	return replacementID, identity, true
}

func (handler *Handler) parseDecisionContext(w http.ResponseWriter, r *http.Request) (int64, sessions.Identity, bool) {
	if r.URL.RawQuery != "" {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return 0, sessions.Identity{}, false
	}
	claimID, ok := parseCanonicalPositiveInt64(r.PathValue("id"))
	if !ok {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return 0, sessions.Identity{}, false
	}
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok || handler.service == nil {
		writeAdminClaimError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return 0, sessions.Identity{}, false
	}
	return claimID, identity, true
}

func (handler *Handler) List(w http.ResponseWriter, r *http.Request) {
	setAdminClaimJSONHeaders(w)
	filter, ok := parseAdminClaimFilter(r.URL.RawQuery)
	if !ok {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.service == nil {
		writeAdminClaimError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	page, err := handler.service.ListClaims(r.Context(), filter)
	if err != nil {
		writeAdminClaimServiceError(w, err)
		return
	}
	items := make([]adminClaimSummaryDTO, len(page.Items))
	for index, item := range page.Items {
		items[index] = toAdminClaimSummaryDTO(item)
	}
	writeAdminClaimJSON(w, http.StatusOK, adminClaimsPageDTO{
		Items: items, Page: page.Page, Limit: page.Limit, Total: strconv.FormatInt(page.Total, 10),
	})
}

func (handler *Handler) Get(w http.ResponseWriter, r *http.Request) {
	setAdminClaimJSONHeaders(w)
	claimID, ok := parseCanonicalPositiveInt64(r.PathValue("id"))
	if !ok {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.service == nil {
		writeAdminClaimError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	detail, err := handler.service.GetClaim(r.Context(), claimID)
	if err != nil {
		writeAdminClaimServiceError(w, err)
		return
	}
	writeAdminClaimJSON(w, http.StatusOK, toAdminClaimDetailDTO(detail))
}

// Le parseur traite la query comme un contrat fermé : tout nom inconnu, valeur
// vide ou paramètre répété est refusé. page/limit restent une pagination
// classique et order_id/order_number sont deux filtres mutuellement exclusifs.
func parseAdminClaimFilter(rawQuery string) (ClaimFilter, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return ClaimFilter{}, false
	}
	allowed := map[string]bool{"page": true, "limit": true, "status": true, "order_id": true, "order_number": true}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 || values[0] == "" {
			return ClaimFilter{}, false
		}
	}
	filter := ClaimFilter{Page: 1, Limit: 40}
	if values, found := query["page"]; found {
		value, ok := parseCanonicalPositiveInt64(values[0])
		if !ok || value > int64(^uint(0)>>1) {
			return ClaimFilter{}, false
		}
		filter.Page = int(value)
	}
	if values, found := query["limit"]; found {
		value, ok := parseCanonicalPositiveInt64(values[0])
		if !ok || value > 100 {
			return ClaimFilter{}, false
		}
		filter.Limit = int(value)
	}
	if values, found := query["status"]; found {
		status := ClaimStatus(values[0])
		if !status.Valid() {
			return ClaimFilter{}, false
		}
		filter.Status = &status
	}
	if values, found := query["order_id"]; found {
		value, ok := parseCanonicalPositiveInt64(values[0])
		if !ok {
			return ClaimFilter{}, false
		}
		filter.OrderID = &value
	}
	if values, found := query["order_number"]; found {
		if !validClaimOrderNumber(values[0]) || filter.OrderID != nil {
			return ClaimFilter{}, false
		}
		value := values[0]
		filter.OrderNumber = &value
	}
	return filter, true
}

// Cette forme canonique évite que plusieurs textes (par exemple 01 et 1)
// identifient la même ressource dans un chemin, une query ou un DTO JSON.
func parseCanonicalPositiveInt64(value string) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for index := range value {
		if value[index] < '0' || value[index] > '9' {
			return 0, false
		}
	}
	number, err := strconv.ParseInt(value, 10, 64)
	return number, err == nil && number > 0
}

// La taille est bornée pendant la lecture. La validation sépare ensuite les
// garanties lexicales (UTF-8, objet racine, doublons) du décodage typé, qui
// refuse les champs inconnus, puis exige EOF après l'unique document JSON.
func decodeAdminClaimJSON(w http.ResponseWriter, r *http.Request, destination any, allowed map[string]bool) bool {
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isAdminClaimJSONContentType(contentTypes[0]) {
		writeAdminClaimError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxAdminClaimBody+1))
	if len(payload) > maxAdminClaimBody {
		writeAdminClaimError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	if err := validateAdminClaimJSON(json.NewDecoder(bytes.NewReader(payload)), allowed, true); err != nil {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

// Ce parcours par tokens détecte les clés dupliquées à tous les niveaux. Sans
// lui, encoding/json accepterait {"quantity":1,"quantity":5} en conservant
// silencieusement une valeur, ce qui rendrait la requête ambiguë.
func validateAdminClaimJSON(decoder *json.Decoder, allowed map[string]bool, root bool) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]bool)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok || seen[key] || (root && !allowed[key]) {
				return errors.New("invalid JSON field")
			}
			seen[key] = true
			if err := validateAdminClaimJSON(decoder, allowed, false); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := validateAdminClaimJSON(decoder, allowed, false); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}

func isAdminClaimJSONContentType(value string) bool {
	mediaType, parameters, err := mime.ParseMediaType(value)
	if err != nil || mediaType != "application/json" {
		return false
	}
	if len(parameters) == 0 {
		return true
	}
	charset, ok := parameters["charset"]
	return len(parameters) == 1 && ok && strings.EqualFold(charset, "utf-8")
}

func toAdminClaimDTO(claim Claim) adminClaimDTO {
	return adminClaimDTO{
		ID: strconv.FormatInt(claim.ID, 10), OrderID: strconv.FormatInt(claim.OrderID, 10),
		OrderItemID: strconv.FormatInt(claim.OrderItemID, 10), Reason: string(claim.Reason),
		Description: claim.Description, Status: string(claim.Status),
		ClaimedQuantity:      claim.ClaimedQuantity.PostgreSQLString(),
		CreatedByAdminUserID: strconv.FormatInt(claim.CreatedByAdminUserID, 10),
		CreatedAt:            claim.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: claim.UpdatedAt.UTC().Format(time.RFC3339Nano),
		ResolvedAt: formatAdminClaimTime(claim.ResolvedAt), ResolvedByAdminUserID: formatAdminClaimID(claim.ResolvedByAdminUserID),
		DecisionComment: claim.DecisionComment,
	}
}

func toAdminClaimSummaryDTO(summary ClaimSummary) adminClaimSummaryDTO {
	return adminClaimSummaryDTO{
		Claim: toAdminClaimDTO(summary.Claim),
		Order: adminClaimOrderDTO{
			Number: summary.OrderNumber, CustomerUserID: strconv.FormatInt(summary.CustomerUserID, 10),
			CompanyID: formatAdminClaimID(summary.CompanyID), CreatedByUserID: strconv.FormatInt(summary.CreatedByUserID, 10),
			CustomerNumber: summary.CustomerNumber, CustomerName: summary.CustomerName,
			CustomerEmail: summary.CustomerEmail, CustomerPhone: summary.CustomerPhone,
		},
		Item: adminClaimSummaryItemDTO{
			ProductReference: summary.ProductReference, ProductName: summary.ProductName,
			ProductUnit: summary.ProductUnit, OrderedQuantity: summary.OrderedQuantity.PostgreSQLString(),
		},
	}
}

func toAdminClaimDetailDTO(detail ClaimDetail) adminClaimDetailDTO {
	summary := toAdminClaimSummaryDTO(detail.Summary)
	events := make([]adminClaimEventDTO, len(detail.Events))
	for index, event := range detail.Events {
		events[index] = adminClaimEventDTO{
			ID: strconv.FormatInt(event.ID, 10), ClaimID: strconv.FormatInt(event.ClaimID, 10),
			EventType: string(event.EventType), CreatedByAdminUserID: strconv.FormatInt(event.CreatedByAdminUserID, 10),
			CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	var outcome *adminClaimOutcomeDTO
	if detail.Outcome != nil {
		outcome = &adminClaimOutcomeDTO{
			ID: strconv.FormatInt(detail.Outcome.ID, 10), ClaimID: strconv.FormatInt(detail.Outcome.ClaimID, 10),
			Type:                 string(detail.Outcome.OutcomeType),
			CreatedByAdminUserID: strconv.FormatInt(detail.Outcome.CreatedByAdminUserID, 10),
			CreatedAt:            detail.Outcome.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	var creditNote *adminClaimCreditNoteDTO
	if detail.CreditNote != nil {
		creditNote = &adminClaimCreditNoteDTO{
			ID:                   strconv.FormatInt(detail.CreditNote.ID, 10),
			ClaimOutcomeID:       strconv.FormatInt(detail.CreditNote.ClaimOutcomeID, 10),
			SourceInvoiceID:      strconv.FormatInt(detail.CreditNote.SourceInvoiceID, 10),
			OwnerUserID:          formatAdminClaimID(detail.CreditNote.OwnerUserID),
			OwnerCompanyID:       formatAdminClaimID(detail.CreditNote.OwnerCompanyID),
			InitialAmount:        detail.CreditNote.InitialAmount.PostgreSQLString(),
			RemainingAmount:      detail.CreditNote.RemainingAmount.PostgreSQLString(),
			CreatedByAdminUserID: strconv.FormatInt(detail.CreditNote.CreatedByAdminUserID, 10),
			CreatedAt:            detail.CreditNote.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	var replacement *adminClaimReplacementDTO
	if detail.Replacement != nil {
		replacementEvents := make([]adminReplacementEventDTO, len(detail.Replacement.Events))
		for index, event := range detail.Replacement.Events {
			replacementEvents[index] = adminReplacementEventDTO{
				ID: strconv.FormatInt(event.ID, 10), ReplacementID: strconv.FormatInt(event.ReplacementID, 10),
				EventType: string(event.EventType), AdminUserID: strconv.FormatInt(event.AdminUserID, 10),
				CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339Nano),
			}
		}
		replacement = &adminClaimReplacementDTO{
			ID: strconv.FormatInt(detail.Replacement.ID, 10), ClaimOutcomeID: strconv.FormatInt(detail.Replacement.ClaimOutcomeID, 10),
			ProductID: formatAdminClaimID(detail.Replacement.ProductID), ProductReference: detail.Replacement.ProductReference,
			ProductName: detail.Replacement.ProductName, ProductUnit: detail.Replacement.ProductUnit,
			Quantity: detail.Replacement.Quantity.PostgreSQLString(), DeliveryAddress: detail.Replacement.DeliveryAddress,
			DeliveryPostalCode: detail.Replacement.DeliveryPostalCode, DeliveryLocality: detail.Replacement.DeliveryLocality,
			DeliveryCountry: detail.Replacement.DeliveryCountry, Status: string(detail.Replacement.Status),
			PlannedDeliveryDate:    formatAdminClaimDate(detail.Replacement.PlannedDeliveryDate),
			CreatedByAdminUserID:   strconv.FormatInt(detail.Replacement.CreatedByAdminUserID, 10),
			CreatedAt:              detail.Replacement.CreatedAt.UTC().Format(time.RFC3339Nano),
			UpdatedAt:              detail.Replacement.UpdatedAt.UTC().Format(time.RFC3339Nano),
			PreparedByAdminUserID:  formatAdminClaimID(detail.Replacement.PreparedByAdminUserID),
			PreparedAt:             formatAdminClaimTime(detail.Replacement.PreparedAt),
			DeliveredByAdminUserID: formatAdminClaimID(detail.Replacement.DeliveredByAdminUserID),
			DeliveredAt:            formatAdminClaimTime(detail.Replacement.DeliveredAt), Events: replacementEvents,
		}
	}
	return adminClaimDetailDTO{
		Claim: summary.Claim,
		Order: summary.Order,
		Item: adminClaimDetailItemDTO{
			ProductReference: detail.Item.ProductReference, ProductName: detail.Item.ProductName,
			ProductDetail: detail.Item.ProductDetail, ProductOrigin: detail.Item.ProductOrigin,
			ProductUnit: detail.Item.ProductUnit, OrderedQuantity: detail.Item.OrderedQuantity.PostgreSQLString(),
			UnitPriceCents: int32(detail.Item.UnitPriceCents), VATRate: detail.Item.VATRate.PostgreSQLString(),
			LineHTExactCents: detail.Item.LineHTExactCents, LineTotalCents: detail.Item.LineTotalCents,
		},
		Events: events, Outcome: outcome, CreditNote: creditNote, Replacement: replacement,
	}
}

func formatAdminClaimDate(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.Format("2006-01-02")
	return &formatted
}

func formatAdminClaimID(value *int64) *string {
	if value == nil {
		return nil
	}
	formatted := strconv.FormatInt(*value, 10)
	return &formatted
}

func formatAdminClaimTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339Nano)
	return &formatted
}

// Les sentinels peuvent être enveloppées par le Service ou le Repository :
// errors.Is conserve leur classification HTTP sans dépendre de leur texte.
// Le défaut neutralise toute cause technique en une réponse publique générique.
func writeAdminClaimServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidClaimFilter):
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrInvalidQuantity):
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_quantity", "Quantité réclamée invalide.")
	case errors.Is(err, ErrInvalidReason):
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_reason", "Motif de réclamation invalide.")
	case errors.Is(err, ErrDescriptionRequired), errors.Is(err, ErrDescriptionTooLong):
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_description", "Description de réclamation invalide.")
	case errors.Is(err, ErrAdminNotAllowed):
		writeAdminClaimError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrOrderNotFound), errors.Is(err, ErrOrderItemNotFound), errors.Is(err, ErrClaimNotFound):
		writeAdminClaimError(w, http.StatusNotFound, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrOrderNotDelivered):
		writeAdminClaimError(w, http.StatusConflict, "order_not_delivered", "La commande doit être livrée avant de créer une réclamation.")
	case errors.Is(err, ErrClaimQuantityExceeded):
		writeAdminClaimError(w, http.StatusConflict, "claim_quantity_exceeded", "La quantité réclamée dépasse la quantité disponible.")
	case errors.Is(err, ErrClaimAlreadyResolved):
		writeAdminClaimError(w, http.StatusConflict, "claim_already_resolved", "Cette réclamation a déjà été traitée.")
	case errors.Is(err, ErrInvalidOutcome):
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_outcome", "Résolution de réclamation invalide.")
	case errors.Is(err, ErrInvalidDecisionComment):
		writeAdminClaimError(w, http.StatusBadRequest, "invalid_decision_comment", "Commentaire de décision invalide.")
	case errors.Is(err, ErrCreditNoteAmountTooSmall):
		writeAdminClaimError(w, http.StatusConflict, "credit_note_amount_too_small", "Le montant de cette réclamation est insuffisant pour créer un avoir.")
	case errors.Is(err, ErrReplacementNotFound):
		writeAdminClaimError(w, http.StatusNotFound, "replacement_not_found", "Remplacement introuvable.")
	case errors.Is(err, ErrInvalidReplacementTransition):
		writeAdminClaimError(w, http.StatusConflict, "invalid_replacement_transition", "Ce remplacement ne peut pas effectuer cette transition.")
	case errors.Is(err, ErrReplacementInsufficientStock):
		writeAdminClaimError(w, http.StatusConflict, "replacement_insufficient_stock", "Stock insuffisant pour préparer ce remplacement.")
	default:
		writeAdminClaimError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func setAdminClaimJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
}

func writeAdminClaimJSON(w http.ResponseWriter, status int, payload any) {
	setAdminClaimJSONHeaders(w)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// Toutes les erreurs Claims gardent la même enveloppe. code est destiné aux
// décisions du client ; message ne contient qu'une explication publiable.
func writeAdminClaimError(w http.ResponseWriter, status int, code, message string) {
	writeAdminClaimJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
