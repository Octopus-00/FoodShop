package products

import (
	"context"
	"errors"
	"net/http"
	"time"

	"foodshop/api/internal/catalogaudience"
)

type adminUpdateService interface {
	UpdateAdminProduct(context.Context, int64, AdminUpdateInput) (AdminProduct, error)
}
type adminAudienceUpdateService interface {
	UpdateAdminProductForAudience(context.Context, catalogaudience.Audience, int64, AdminUpdateInput) (AdminProduct, error)
}

type adminUpdateProductRequest struct {
	Name              string  `json:"name"`
	Detail            *string `json:"detail"`
	CategoryID        string  `json:"category_id"`
	SubcategoryID     string  `json:"subcategory_id"`
	PriceCents        int32   `json:"price_cents"`
	Unit              string  `json:"unit"`
	UnitQuantity      *string `json:"unit_quantity"`
	UnitContentValue  *string `json:"unit_content_value"`
	UnitContentUnit   *string `json:"unit_content_unit"`
	WeightKg          *string `json:"weight_kg"`
	Origin            *string `json:"origin"`
	TaxCategoryID     string  `json:"tax_category_id"`
	MinimumStock      string  `json:"minimum_stock"`
	ExpectedUpdatedAt string  `json:"expected_updated_at"`
}

func (h *Handler) UpdateAdmin(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	audience, audienceOK := parseAdminAudienceOnly(r)
	if !audienceOK {
		writeInvalidProductRequest(w)
		return
	}
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	var request adminUpdateProductRequest
	if !decodeProductJSON(w, r, &request) {
		return
	}
	categoryID, categoryOK := parseProductID(request.CategoryID)
	subcategoryID, subcategoryOK := parseProductID(request.SubcategoryID)
	taxID, taxOK := parseProductID(request.TaxCategoryID)
	expected, timeErr := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if !categoryOK || !subcategoryOK || !taxOK || timeErr != nil {
		writeInvalidProductRequest(w)
		return
	}
	service, ok := h.service.(adminUpdateService)
	if !ok {
		writeProductError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	input := AdminUpdateInput{Name: request.Name, Detail: request.Detail, CategoryID: categoryID, SubcategoryID: subcategoryID, PriceCents: request.PriceCents, Unit: request.Unit, UnitQuantity: request.UnitQuantity, UnitContentValue: request.UnitContentValue, UnitContentUnit: request.UnitContentUnit, WeightKg: request.WeightKg, Origin: request.Origin, TaxCategoryID: taxID, MinimumStock: request.MinimumStock, ExpectedUpdatedAt: expected}
	var product AdminProduct
	var err error
	if audienceService, supported := h.service.(adminAudienceUpdateService); supported {
		product, err = audienceService.UpdateAdminProductForAudience(r.Context(), audience, id, input)
	} else {
		product, err = service.UpdateAdminProduct(r.Context(), id, input)
	}
	if err != nil {
		switch {
		case errors.Is(err, ErrProductVersionConflict):
			writeProductError(w, 409, "stale_product", "Le produit a été modifié entre-temps.")
		case errors.Is(err, ErrProductPricePromotionConflict):
			writeProductError(w, 409, "promotion_price_conflict", "Le prix normal doit rester supérieur au prix promotionnel.")
		default:
			writeProductServiceError(w, err)
		}
		return
	}
	writeProductJSON(w, http.StatusOK, productEnvelope{Product: toProductDTO(product)})
}
