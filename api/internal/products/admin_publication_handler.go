package products

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"foodshop/api/internal/catalogaudience"
)

type adminPublishService interface {
	ListUnpublishedProducts(context.Context, catalogaudience.Audience, string) ([]UnpublishedProduct, error)
	PublishExistingProduct(context.Context, catalogaudience.Audience, int64, PublishExistingInput) (AdminProduct, error)
}

type publishExistingRequest struct {
	CategoryID    string `json:"category_id"`
	SubcategoryID string `json:"subcategory_id"`
	PriceCents    int32  `json:"price_cents"`
	Active        *bool  `json:"active"`
}

func (h *Handler) ListUnpublishedAdmin(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	for key, values := range r.URL.Query() {
		if (key != "customer_type" && key != "q") || len(values) != 1 {
			writeInvalidProductRequest(w)
			return
		}
	}
	audience, ok := parseAdminAudience(r)
	service, serviceOK := h.service.(adminPublishService)
	if !ok || !serviceOK {
		writeInvalidProductRequest(w)
		return
	}
	items, err := service.ListUnpublishedProducts(r.Context(), audience, r.URL.Query().Get("q"))
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	type itemDTO struct {
		ID             string  `json:"id"`
		TaxCategoryID  string  `json:"tax_category_id"`
		Reference      string  `json:"reference"`
		Name           string  `json:"name"`
		MinimumStock   string  `json:"minimum_stock"`
		ImageAvailable bool    `json:"image_available"`
		StockQuantity  *string `json:"stock_quantity"`
	}
	result := make([]itemDTO, len(items))
	for i, item := range items {
		result[i] = itemDTO{strconv.FormatInt(item.ID, 10), strconv.FormatInt(item.TaxCategoryID, 10), item.Reference, item.Name, item.MinimumStock, item.ImageAvailable, item.StockQuantity}
	}
	writeProductJSON(w, http.StatusOK, struct {
		Items []itemDTO `json:"items"`
	}{Items: result})
}

func (h *Handler) PublishExistingAdmin(w http.ResponseWriter, r *http.Request) {
	setProductJSONHeaders(w)
	audience, ok := parseAdminAudienceOnly(r)
	productID, idOK := parseProductID(r.PathValue("id"))
	var request publishExistingRequest
	if !ok || !idOK || !decodeProductJSON(w, r, &request) {
		if !ok || !idOK {
			writeInvalidProductRequest(w)
		}
		return
	}
	categoryID, categoryOK := parseProductID(request.CategoryID)
	subcategoryID, subcategoryOK := parseProductID(request.SubcategoryID)
	service, serviceOK := h.service.(adminPublishService)
	if !categoryOK || !subcategoryOK || request.Active == nil || !serviceOK {
		writeInvalidProductRequest(w)
		return
	}
	product, err := service.PublishExistingProduct(r.Context(), audience, productID, PublishExistingInput{
		CategoryID: categoryID, SubcategoryID: subcategoryID, PriceCents: request.PriceCents, Active: *request.Active,
	})
	if err != nil {
		if errorsIsPublicationExists(err) {
			writeProductError(w, http.StatusConflict, "publication_already_exists", "Le produit est déjà publié dans ce catalogue.")
			return
		}
		writeProductServiceError(w, err)
		return
	}
	writeProductJSON(w, http.StatusCreated, productEnvelope{Product: toProductDTO(product)})
}

func errorsIsPublicationExists(err error) bool {
	return errors.Is(err, ErrPublicationExists)
}
