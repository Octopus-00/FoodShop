package promotions

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"foodshop/api/internal/catalogaudience"
)

type AdminPromotionService interface {
	List(context.Context, AdminListInput) (AdminListResult, error)
	Create(context.Context, AdminCreateInput) (AdminPromotion, error)
	Update(context.Context, int64, AdminUpdateInput) (AdminPromotion, error)
	Disable(context.Context, int64) error
}

type adminAudiencePromotionService interface {
	ListForAudience(context.Context, catalogaudience.Audience, AdminListInput) (AdminListResult, error)
	CreateForAudience(context.Context, catalogaudience.Audience, AdminCreateInput) (AdminPromotion, error)
	UpdateForAudience(context.Context, catalogaudience.Audience, int64, AdminUpdateInput) (AdminPromotion, error)
	DisableForAudience(context.Context, catalogaudience.Audience, int64) error
}

func (h *Handler) WithAdminService(service AdminPromotionService) *Handler {
	h.admin = service
	return h
}

type adminPromotionDTO struct {
	ID                    string  `json:"promotion_id"`
	ProductID             string  `json:"product_id"`
	Reference             string  `json:"reference"`
	ProductName           string  `json:"product_name"`
	NormalPriceCents      int32   `json:"normal_price_net_cents"`
	PromotionalPriceCents int32   `json:"promotional_price_net_cents"`
	MinimumQuantity       *int32  `json:"minimum_quantity"`
	Active                bool    `json:"active"`
	StartsAt              *string `json:"starts_at"`
	EndsAt                *string `json:"ends_at"`
	Status                string  `json:"status"`
	Effective             bool    `json:"effective"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
}
type adminPromotionPageDTO struct {
	Items []adminPromotionListItemDTO `json:"items"`
	Page  int                         `json:"page"`
	Limit int                         `json:"limit"`
	Total string                      `json:"total"`
}
type adminPromotionListItemDTO struct {
	PromotionID           *string `json:"promotion_id"`
	ProductID             string  `json:"product_id"`
	Reference             string  `json:"reference"`
	ProductName           string  `json:"product_name"`
	CategoryName          string  `json:"category_name"`
	SubcategoryName       string  `json:"subcategory_name"`
	NormalPriceCents      int32   `json:"normal_price_net_cents"`
	PromotionalPriceCents *int32  `json:"promotional_price_net_cents"`
	MinimumQuantity       *int32  `json:"minimum_quantity"`
	Active                *bool   `json:"active"`
	StartsAt              *string `json:"starts_at"`
	EndsAt                *string `json:"ends_at"`
	Status                string  `json:"status"`
	Effective             bool    `json:"effective"`
	CreatedAt             *string `json:"created_at"`
	UpdatedAt             *string `json:"updated_at"`
}
type adminPromotionWriteRequest struct {
	ProductID             string                 `json:"product_id,omitempty"`
	PromotionalPriceCents *int32                 `json:"promotional_price_net_cents"`
	MinimumQuantity       nullableInt32Field     `json:"minimum_quantity"`
	Active                *bool                  `json:"active"`
	StartsAt              nullableTimestampField `json:"starts_at"`
	EndsAt                nullableTimestampField `json:"ends_at"`
}

func (h *Handler) ListAdmin(w http.ResponseWriter, r *http.Request) {
	setPromotionJSONHeaders(w)
	input, ok := parseAdminPromotionQuery(r)
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	audience, audienceOK := parseAdminPromotionAudience(r)
	if !audienceOK {
		writeInvalidPromotionRequest(w)
		return
	}
	var result AdminListResult
	var err error
	if service, ok := h.admin.(adminAudiencePromotionService); ok {
		result, err = service.ListForAudience(r.Context(), audience, input)
	} else {
		result, err = h.admin.List(r.Context(), input)
	}
	if err != nil {
		writePromotionServiceError(w, err)
		return
	}
	items := make([]adminPromotionListItemDTO, len(result.Items))
	for i := range result.Items {
		items[i] = toAdminPromotionListItemDTO(result.Items[i])
	}
	page, limit := input.Page, input.Limit
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = 40
	}
	writePromotionJSON(w, http.StatusOK, adminPromotionPageDTO{Items: items, Page: page, Limit: limit, Total: strconv.FormatInt(result.Total, 10)})
}

func toAdminPromotionListItemDTO(x AdminPromotionListItem) adminPromotionListItemDTO {
	dto := adminPromotionListItemDTO{ProductID: strconv.FormatInt(x.ProductID, 10), Reference: x.ProductReference,
		ProductName: x.ProductName, CategoryName: x.CategoryName, SubcategoryName: x.SubcategoryName,
		NormalPriceCents: x.NormalPriceCents, Status: x.Status, Effective: x.Status == PromotionStatusEffective}
	if x.Promotion == nil {
		return dto
	}
	id := strconv.FormatInt(x.Promotion.ID, 10)
	createdAt := x.Promotion.CreatedAt.UTC().Format(time.RFC3339Nano)
	updatedAt := x.Promotion.UpdatedAt.UTC().Format(time.RFC3339Nano)
	dto.PromotionID, dto.PromotionalPriceCents, dto.MinimumQuantity, dto.Active = &id, &x.Promotion.PromotionalPriceCents, x.Promotion.MinimumQuantity, &x.Promotion.Active
	dto.StartsAt, dto.EndsAt = formatPromotionTime(x.Promotion.StartsAt), formatPromotionTime(x.Promotion.EndsAt)
	dto.CreatedAt, dto.UpdatedAt = &createdAt, &updatedAt
	return dto
}

func (h *Handler) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	audience, audienceOK := parseAdminPromotionAudienceOnly(r)
	if !audienceOK {
		writeInvalidPromotionRequest(w)
		return
	}
	var q adminPromotionWriteRequest
	if !decodePromotionJSON(w, r, &q) {
		return
	}
	id, ok := parsePromotionID(q.ProductID)
	starts, ends, fieldsOK := parseAdminWrite(q)
	if !ok || !fieldsOK {
		writeInvalidPromotionRequest(w)
		return
	}
	input := AdminCreateInput{ProductID: id, PromotionalPriceCents: *q.PromotionalPriceCents,
		MinimumQuantity: q.MinimumQuantity.Value, Active: *q.Active, StartsAt: starts, EndsAt: ends}
	var item AdminPromotion
	var err error
	if service, supported := h.admin.(adminAudiencePromotionService); supported {
		item, err = service.CreateForAudience(r.Context(), audience, input)
	} else {
		item, err = h.admin.Create(r.Context(), input)
	}
	if err != nil {
		writeAdminPromotionError(w, err)
		return
	}
	writePromotionJSON(w, http.StatusCreated, toAdminPromotionDTO(item))
}
func (h *Handler) UpdateAdmin(w http.ResponseWriter, r *http.Request) {
	audience, audienceOK := parseAdminPromotionAudienceOnly(r)
	if !audienceOK {
		writeInvalidPromotionRequest(w)
		return
	}
	id, ok := parsePromotionID(r.PathValue("id"))
	var q adminPromotionWriteRequest
	if !ok || !decodePromotionJSON(w, r, &q) {
		if !ok {
			writeInvalidPromotionRequest(w)
		}
		return
	}
	if q.ProductID != "" {
		writeInvalidPromotionRequest(w)
		return
	}
	starts, ends, fieldsOK := parseAdminWrite(q)
	if !fieldsOK {
		writeInvalidPromotionRequest(w)
		return
	}
	input := AdminUpdateInput{PromotionalPriceCents: *q.PromotionalPriceCents,
		MinimumQuantity: q.MinimumQuantity.Value, MinimumQuantityPresent: q.MinimumQuantity.Present,
		Active: *q.Active, StartsAt: starts, EndsAt: ends}
	var item AdminPromotion
	var err error
	if service, supported := h.admin.(adminAudiencePromotionService); supported {
		item, err = service.UpdateForAudience(r.Context(), audience, id, input)
	} else {
		item, err = h.admin.Update(r.Context(), id, input)
	}
	if err != nil {
		writeAdminPromotionError(w, err)
		return
	}
	writePromotionJSON(w, http.StatusOK, toAdminPromotionDTO(item))
}
func (h *Handler) DisableAdmin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	audience, audienceOK := parseAdminPromotionAudienceOnly(r)
	if !audienceOK {
		writeInvalidPromotionRequest(w)
		return
	}
	id, ok := parsePromotionID(r.PathValue("id"))
	if !ok {
		writeInvalidPromotionRequest(w)
		return
	}
	var err error
	if service, supported := h.admin.(adminAudiencePromotionService); supported {
		err = service.DisableForAudience(r.Context(), audience, id)
	} else {
		err = h.admin.Disable(r.Context(), id)
	}
	if err != nil {
		writeAdminPromotionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseAdminWrite(q adminPromotionWriteRequest) (*time.Time, *time.Time, bool) {
	if q.PromotionalPriceCents == nil || q.Active == nil || !q.StartsAt.Present || !q.EndsAt.Present {
		return nil, nil, false
	}
	s, ok := parseNullablePromotionTime(q.StartsAt)
	if !ok {
		return nil, nil, false
	}
	e, ok := parseNullablePromotionTime(q.EndsAt)
	return s, e, ok
}
func parseAdminPromotionQuery(r *http.Request) (AdminListInput, bool) {
	var x AdminListInput
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return x, false
	}
	allowed := map[string]bool{"page": true, "limit": true, "q": true, "status": true, "customer_type": true}
	for k, v := range query {
		if !allowed[k] || len(v) != 1 {
			return x, false
		}
	}
	var ok bool
	if v := r.URL.Query().Get("page"); v != "" {
		x.Page, ok = parseSmallInt(v, 1, 1<<30)
		if !ok {
			return x, false
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		x.Limit, ok = parseSmallInt(v, 1, 100)
		if !ok {
			return x, false
		}
	}
	x.Search = r.URL.Query().Get("q")
	x.Status = strings.ToUpper(r.URL.Query().Get("status"))
	return x, true
}

func parseAdminPromotionAudience(r *http.Request) (catalogaudience.Audience, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", false
	}
	values, present := query["customer_type"]
	if !present {
		return catalogaudience.Individual, true
	}
	if len(values) != 1 {
		return "", false
	}
	audience := catalogaudience.Audience(values[0])
	return audience, catalogaudience.Valid(audience)
}

func parseAdminPromotionAudienceOnly(r *http.Request) (catalogaudience.Audience, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", false
	}
	for key := range query {
		if key != "customer_type" {
			return "", false
		}
	}
	return parseAdminPromotionAudience(r)
}
func parseSmallInt(v string, min, max int) (int, bool) {
	if len(v) > 1 && v[0] == '0' {
		return 0, false
	}
	n, e := strconv.Atoi(v)
	return n, e == nil && n >= min && n <= max
}
func toAdminPromotionDTO(x AdminPromotion) adminPromotionDTO {
	return adminPromotionDTO{ID: strconv.FormatInt(x.ID, 10), ProductID: strconv.FormatInt(x.ProductID, 10), Reference: x.ProductReference, ProductName: x.ProductName, NormalPriceCents: x.NormalPriceCents, PromotionalPriceCents: x.PromotionalPriceCents, MinimumQuantity: x.MinimumQuantity, Active: x.Active, StartsAt: formatPromotionTime(x.StartsAt), EndsAt: formatPromotionTime(x.EndsAt), Status: x.Status, Effective: x.Status == PromotionStatusEffective, CreatedAt: x.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: x.UpdatedAt.UTC().Format(time.RFC3339Nano)}
}
func writeAdminPromotionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrPromotionExists):
		writePromotionError(w, 409, "conflict", "Une promotion existe déjà pour ce produit.")
	case errors.Is(err, ErrPromotionNotFound), errors.Is(err, ErrProductNotFound):
		writePromotionError(w, 404, "not_found", "Ressource introuvable.")
	case errors.Is(err, ErrPromotionPriceConflict):
		writePromotionError(w, 422, "invalid_price", "Prix promotionnel invalide.")
	case errors.Is(err, ErrInvalidPromotion):
		writePromotionError(w, 400, "invalid_request", "Données de promotion invalides.")
	default:
		writePromotionError(w, 500, "internal_error", "Impossible d'enregistrer la promotion.")
	}
}
