package products

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
)

type adminListService interface {
	ListAdmin(context.Context, AdminListInput, time.Time) (AdminProductPage, error)
}
type adminTaxonomyService interface {
	ListAdminTaxonomy(context.Context, catalogaudience.Audience) (AdminTaxonomy, error)
}
type legacyAdminTaxonomyService interface {
	ListAdminTaxonomy(context.Context) (AdminTaxonomy, error)
}

type adminProductSummaryDTO struct {
	ID                string  `json:"id"`
	Reference         string  `json:"reference"`
	Name              string  `json:"name"`
	Detail            *string `json:"detail"`
	CategoryID        string  `json:"category_id"`
	CategoryName      string  `json:"category_name"`
	CategoryActive    bool    `json:"category_active"`
	SubcategoryID     string  `json:"subcategory_id"`
	SubcategoryName   string  `json:"subcategory_name"`
	SubcategoryActive bool    `json:"subcategory_active"`
	PriceCents        int32   `json:"price_cents"`
	TaxCategoryID     string  `json:"tax_category_id"`
	TaxRate           string  `json:"tax_rate"`
	Unit              string  `json:"unit"`
	Origin            *string `json:"origin"`
	StockQuantity     *string `json:"stock_quantity"`
	MinimumStock      string  `json:"minimum_stock"`
	Critical          bool    `json:"critical"`
	Active            bool    `json:"active"`
	ImageAvailable    bool    `json:"image_available"`
	PromotionExists   bool    `json:"promotion_exists"`
	PromotionStatus   string  `json:"promotion_status"`
	UpdatedAt         string  `json:"updated_at"`
}

type adminProductPageDTO struct {
	Items []adminProductSummaryDTO `json:"items"`
	Page  int                      `json:"page"`
	Limit int                      `json:"limit"`
	Total string                   `json:"total"`
}

func (h *Handler) ListAdmin(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	input, ok := parseAdminProductQuery(r)
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	service, ok := h.service.(adminListService)
	if !ok {
		writeProductServiceError(w, serviceError("admin list dependencies", errAdminListUnavailable))
		return
	}
	result, err := service.ListAdmin(r.Context(), input, time.Now())
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	page, limit := input.Page, input.Limit
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = 40
	}
	items := make([]adminProductSummaryDTO, len(result.Items))
	for i, x := range result.Items {
		items[i] = toAdminProductSummaryDTO(x)
	}
	writeProductJSON(w, http.StatusOK, adminProductPageDTO{items, page, limit, strconv.FormatInt(result.Total, 10)})
}

func (h *Handler) ListAdminTaxonomy(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	audience, ok := parseAdminAudienceOnly(r)
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	service, ok := h.service.(adminTaxonomyService)
	var result AdminTaxonomy
	var err error
	if ok {
		result, err = service.ListAdminTaxonomy(r.Context(), audience)
	} else if legacy, legacyOK := h.service.(legacyAdminTaxonomyService); legacyOK && audience == catalogaudience.Individual {
		result, err = legacy.ListAdminTaxonomy(r.Context())
	} else {
		writeProductServiceError(w, serviceError("admin taxonomy dependencies", errAdminListUnavailable))
		return
	}
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	type categoryDTO struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Active bool   `json:"active"`
	}
	type subcategoryDTO struct {
		ID         string `json:"id"`
		CategoryID string `json:"category_id"`
		Name       string `json:"name"`
		Active     bool   `json:"active"`
	}
	categories := make([]categoryDTO, len(result.Categories))
	for i, x := range result.Categories {
		categories[i] = categoryDTO{strconv.FormatInt(x.ID, 10), x.Name, x.Active}
	}
	subcategories := make([]subcategoryDTO, len(result.Subcategories))
	for i, x := range result.Subcategories {
		subcategories[i] = subcategoryDTO{strconv.FormatInt(x.ID, 10), strconv.FormatInt(x.CategoryID, 10), x.Name, x.Active}
	}
	writeProductJSON(w, http.StatusOK, struct {
		Categories    []categoryDTO    `json:"categories"`
		Subcategories []subcategoryDTO `json:"subcategories"`
	}{categories, subcategories})
}

var errAdminListUnavailable = &adminListUnavailableError{}

type adminListUnavailableError struct{}

func (*adminListUnavailableError) Error() string { return "admin product list unavailable" }

func parseAdminProductQuery(r *http.Request) (AdminListInput, bool) {
	var input AdminListInput
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return input, false
	}
	allowed := map[string]bool{"page": true, "limit": true, "q": true, "active": true, "category_id": true, "subcategory_id": true, "customer_type": true}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 {
			return input, false
		}
	}
	var ok bool
	input.Audience, ok = parseAdminAudience(r)
	if !ok {
		return input, false
	}
	parseInt := func(key string, min, max int) (int, bool) {
		value := r.URL.Query().Get(key)
		if value == "" {
			return 0, true
		}
		if len(value) > 1 && value[0] == '0' {
			return 0, false
		}
		n, err := strconv.Atoi(value)
		return n, err == nil && n >= min && n <= max
	}
	if input.Page, ok = parseInt("page", 1, 1<<30); !ok {
		return input, false
	}
	if input.Limit, ok = parseInt("limit", 1, 100); !ok {
		return input, false
	}
	input.Search = r.URL.Query().Get("q")
	if !utf8.ValidString(input.Search) || utf8.RuneCountInString(strings.TrimSpace(input.Search)) > 100 {
		return input, false
	}
	if value, exists := r.URL.Query()["active"]; exists {
		if value[0] != "true" && value[0] != "false" {
			return input, false
		}
		parsed := value[0] == "true"
		input.Active = &parsed
	}
	parseID := func(key string) (*int64, bool) {
		value := r.URL.Query().Get(key)
		if value == "" {
			return nil, true
		}
		id, valid := parseProductID(value)
		return &id, valid
	}
	if input.CategoryID, ok = parseID("category_id"); !ok {
		return input, false
	}
	if input.SubcategoryID, ok = parseID("subcategory_id"); !ok {
		return input, false
	}
	return input, true
}

func parseAdminAudience(r *http.Request) (catalogaudience.Audience, bool) {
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

func parseAdminAudienceOnly(r *http.Request) (catalogaudience.Audience, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", false
	}
	for key := range query {
		if key != "customer_type" {
			return "", false
		}
	}
	return parseAdminAudience(r)
}

func toAdminProductSummaryDTO(x AdminProductSummary) adminProductSummaryDTO {
	return adminProductSummaryDTO{
		ID: strconv.FormatInt(x.ID, 10), Reference: x.Reference, Name: x.Name, Detail: x.Detail,
		CategoryID: strconv.FormatInt(x.CategoryID, 10), CategoryName: x.CategoryName, CategoryActive: x.CategoryActive,
		SubcategoryID: strconv.FormatInt(x.SubcategoryID, 10), SubcategoryName: x.SubcategoryName, SubcategoryActive: x.SubcategoryActive,
		PriceCents: x.PriceCents, TaxCategoryID: strconv.FormatInt(x.TaxCategoryID, 10), TaxRate: x.TaxRate,
		Unit: x.Unit, Origin: x.Origin, StockQuantity: x.StockQuantity, MinimumStock: x.MinimumStock,
		Critical: x.Critical, Active: x.Active, ImageAvailable: x.ImageAvailable,
		PromotionExists: x.PromotionExists, PromotionStatus: x.PromotionStatus,
		UpdatedAt: x.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}
