package products

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"time"
)

// La version décrit le contrat documentaire exporté, indépendamment des
// migrations SQL. Elle permet à l'import de choisir explicitement ses règles.
const productExportSchemaVersion = 1

type productExportService interface {
	ExportAdminProducts(context.Context) ([]ExportProduct, error)
}

type productExportDocumentDTO struct {
	SchemaVersion int                       `json:"schema_version"`
	ExportedAt    string                    `json:"exported_at"`
	ProductCount  int                       `json:"product_count"`
	Products      []productExportProductDTO `json:"products"`
}

type productExportProductDTO struct {
	ID                string                        `json:"id"`
	Reference         string                        `json:"reference"`
	ExpectedUpdatedAt string                        `json:"expected_updated_at"`
	Name              string                        `json:"name"`
	Detail            *string                       `json:"detail"`
	Unit              string                        `json:"unit"`
	UnitQuantity      *string                       `json:"unit_quantity"`
	UnitContentValue  *string                       `json:"unit_content_value"`
	UnitContentUnit   *string                       `json:"unit_content_unit"`
	WeightKg          *string                       `json:"weight_kg"`
	Origin            *string                       `json:"origin"`
	TaxCategoryID     string                        `json:"tax_category_id"`
	MinimumStock      string                        `json:"minimum_stock"`
	Publications      []productExportPublicationDTO `json:"publications"`
}

type productExportPublicationDTO struct {
	CustomerType  string `json:"customer_type"`
	CategoryID    string `json:"category_id"`
	SubcategoryID string `json:"subcategory_id"`
	PriceCents    int32  `json:"price_cents"`
	Active        bool   `json:"active"`
}

func (h *Handler) ExportAdmin(w http.ResponseWriter, r *http.Request) {
	exporter, ok := h.service.(productExportService)
	if !ok {
		writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	products, err := exporter.ExportAdminProducts(r.Context())
	if err != nil {
		writeProductServiceError(w, err)
		return
	}
	now := time.Now().UTC()
	document := productExportDocumentDTO{
		SchemaVersion: productExportSchemaVersion,
		ExportedAt:    now.Format(time.RFC3339Nano),
		ProductCount:  len(products),
		Products:      make([]productExportProductDTO, len(products)),
	}
	for i, product := range products {
		document.Products[i] = toProductExportDTO(product)
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		writeProductError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	setProductJSONHeaders(w)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": "foodshop-products-" + now.Format("2006-01-02") + ".json",
	}))
	w.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encoded)
}

func toProductExportDTO(product ExportProduct) productExportProductDTO {
	result := productExportProductDTO{
		ID: strconv.FormatInt(product.ID, 10), Reference: product.Reference,
		ExpectedUpdatedAt: product.ExpectedUpdatedAt.UTC().Format(time.RFC3339Nano),
		Name:              product.Name, Detail: product.Detail, Unit: product.Unit,
		UnitQuantity: product.UnitQuantity, UnitContentValue: product.UnitContentValue,
		UnitContentUnit: product.UnitContentUnit, WeightKg: product.WeightKg,
		Origin: product.Origin, TaxCategoryID: strconv.FormatInt(product.TaxCategoryID, 10),
		MinimumStock: product.MinimumStock,
		Publications: make([]productExportPublicationDTO, len(product.Publications)),
	}
	for i, publication := range product.Publications {
		result.Publications[i] = productExportPublicationDTO{
			CustomerType:  string(publication.Audience),
			CategoryID:    strconv.FormatInt(publication.CategoryID, 10),
			SubcategoryID: strconv.FormatInt(publication.SubcategoryID, 10),
			PriceCents:    publication.PriceCents, Active: publication.Active,
		}
	}
	return result
}
