package products

import (
	"context"
	"net/http"
	"strconv"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalogaudience"
)

type adminCreateService interface {
	CreateAdminProduct(context.Context, CreateInput) (AdminProduct, error)
	ListAdminTaxCategories(context.Context) ([]TaxCategory, error)
}

type adminAudienceCreateService interface {
	CreateAdminProductForAudience(context.Context, catalogaudience.Audience, CreateInput) (AdminProduct, error)
}

type adminCreateProductRequest struct {
	Reference        string  `json:"reference"`
	Name             string  `json:"name"`
	Detail           *string `json:"detail"`
	CategoryID       string  `json:"category_id"`
	SubcategoryID    string  `json:"subcategory_id"`
	PriceCents       int32   `json:"price_cents"`
	Unit             string  `json:"unit"`
	UnitQuantity     *string `json:"unit_quantity"`
	UnitContentValue *string `json:"unit_content_value"`
	UnitContentUnit  *string `json:"unit_content_unit"`
	WeightKg         *string `json:"weight_kg"`
	Origin           *string `json:"origin"`
	TaxCategoryID    string  `json:"tax_category_id"`
	MinimumStock     string  `json:"minimum_stock"`
	Active           *bool   `json:"active"`
}

func (h *Handler) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	audience, audienceOK := parseAdminAudienceOnly(r)
	if !audienceOK {
		writeInvalidProductRequest(w)
		return
	}
	var request adminCreateProductRequest
	if !decodeProductJSON(w, r, &request) {
		return
	}
	if request.Active == nil {
		writeInvalidProductRequest(w)
		return
	}
	categoryID, categoryOK := parseProductID(request.CategoryID)
	subcategoryID, subcategoryOK := parseProductID(request.SubcategoryID)
	taxCategoryID, taxOK := parseProductID(request.TaxCategoryID)
	identity, identityOK := auth.IdentityFromContext(r.Context())
	if !categoryOK || !subcategoryOK || !taxOK {
		writeInvalidProductRequest(w)
		return
	}
	if !identityOK || identity.UserID <= 0 {
		writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	service, ok := h.service.(adminCreateService)
	if !ok {
		writeProductServiceError(w, serviceError("create admin dependencies", errAdminListUnavailable))
		return
	}
	createdBy := identity.UserID
	input := CreateInput{
		Reference: request.Reference, Name: request.Name, Detail: request.Detail,
		CategoryID: categoryID, SubcategoryID: subcategoryID, PriceCents: request.PriceCents,
		Unit: request.Unit, UnitQuantity: request.UnitQuantity, UnitContentValue: request.UnitContentValue,
		UnitContentUnit: request.UnitContentUnit, WeightKg: request.WeightKg, Origin: request.Origin,
		TaxCategoryID: taxCategoryID, MinimumStock: request.MinimumStock, Active: *request.Active,
		CreatedBy: &createdBy,
	}
	var product AdminProduct
	var err error
	if audienceService, supported := h.service.(adminAudienceCreateService); supported {
		product, err = audienceService.CreateAdminProductForAudience(r.Context(), audience, input)
	} else {
		product, err = service.CreateAdminProduct(r.Context(), input)
	}
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/admin/products/"+strconv.FormatInt(product.ID, 10))
	writeProductJSON(w, http.StatusCreated, struct {
		Product struct {
			ID        string `json:"id"`
			Reference string `json:"reference"`
			Name      string `json:"name"`
		} `json:"product"`
	}{Product: struct {
		ID        string `json:"id"`
		Reference string `json:"reference"`
		Name      string `json:"name"`
	}{strconv.FormatInt(product.ID, 10), product.Reference, product.Name}})
}

func (h *Handler) ListAdminTaxCategories(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	if len(r.URL.Query()) != 0 {
		writeInvalidProductRequest(w)
		return
	}
	service, ok := h.service.(adminCreateService)
	if !ok {
		writeProductServiceError(w, serviceError("admin tax dependencies", errAdminListUnavailable))
		return
	}
	result, err := service.ListAdminTaxCategories(r.Context())
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	type taxDTO struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Rate   string `json:"rate"`
		Active bool   `json:"active"`
	}
	items := make([]taxDTO, len(result))
	for i, item := range result {
		items[i] = taxDTO{strconv.FormatInt(item.ID, 10), item.Name, item.Rate, item.Active}
	}
	writeProductJSON(w, http.StatusOK, struct {
		Items []taxDTO `json:"items"`
	}{items})
}
