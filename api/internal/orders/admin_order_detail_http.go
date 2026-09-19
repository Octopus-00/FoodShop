package orders

import (
	"errors"
	"net/http"
	"strconv"
	"time"
)

type adminOrderDetailDTO struct {
	ID                  string                `json:"id"`
	OrderNumber         string                `json:"order_number"`
	CustomerUserID      string                `json:"customer_user_id"`
	CompanyID           *string               `json:"company_id"`
	CreatedByUserID     string                `json:"created_by_user_id"`
	CustomerType        string                `json:"customer_type"`
	Status              string                `json:"status"`
	PaymentMode         string                `json:"payment_mode"`
	PaymentStatus       string                `json:"payment_status"`
	PlannedDeliveryDate string                `json:"planned_delivery_date"`
	Customer            adminOrderCustomerDTO `json:"customer"`
	DeliveryAddress     adminOrderAddressDTO  `json:"delivery_address"`
	Totals              adminOrderTotalsDTO   `json:"totals"`
	CreatedAt           string                `json:"created_at"`
	UpdatedAt           string                `json:"updated_at"`
	Items               []adminOrderItemDTO   `json:"items"`
	Events              []adminOrderEventDTO  `json:"events"`
}

type adminOrderCustomerDTO struct {
	Number *string `json:"number"`
	Name   *string `json:"name"`
	Email  *string `json:"email"`
	Phone  *string `json:"phone"`
}

type adminOrderAddressDTO struct {
	Address    string `json:"address"`
	PostalCode string `json:"postal_code"`
	Locality   string `json:"locality"`
	Country    string `json:"country"`
}
type adminOrderTotalsDTO struct {
	TotalHTExactCents string `json:"total_ht_exact_cents"`
	TotalHTCents      string `json:"total_ht_cents"`
	TotalVATCents     string `json:"total_vat_cents"`
	CashRoundingCents string `json:"cash_rounding_cents"`
	TotalTTCCents     string `json:"total_ttc_cents"`
	TTCRoundingPolicy string `json:"total_ttc_rounding_policy"`
}
type adminOrderItemDTO struct {
	ID               string  `json:"id"`
	ProductID        *string `json:"product_id"`
	ProductReference string  `json:"product_reference"`
	ProductName      string  `json:"product_name"`
	ProductDetail    *string `json:"product_detail"`
	ProductOrigin    *string `json:"product_origin"`
	ProductUnit      string  `json:"product_unit"`
	Quantity         string  `json:"quantity"`
	UnitPriceCents   int32   `json:"unit_price_cents"`
	VATRate          string  `json:"vat_rate"`
	LineHTExactCents string  `json:"line_ht_exact_cents"`
	LineTotalCents   string  `json:"line_total_cents"`
	CreatedAt        string  `json:"created_at"`
}
type adminOrderEventDTO struct {
	ID              string                        `json:"id"`
	EventType       string                        `json:"event_type"`
	CreatedByUserID *string                       `json:"created_by_user_id"`
	CreatedAt       string                        `json:"created_at"`
	Item            *adminOrderEventItemChangeDTO `json:"item"`
}
type adminOrderEventItemChangeDTO struct {
	OrderItemID    string  `json:"order_item_id"`
	ProductID      string  `json:"product_id"`
	Reference      string  `json:"reference"`
	Name           string  `json:"name"`
	QuantityBefore *string `json:"quantity_before"`
	QuantityAfter  *string `json:"quantity_after"`
}

func (handler *Handler) GetAdminOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAdminOrderID(r.PathValue("id"))
	if !ok {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.adminDetail == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	detail, err := handler.adminDetail.FindAdminOrderDetail(r.Context(), id)
	if errors.Is(err, ErrOrderNotFound) {
		writeAdminOrdersError(w, http.StatusNotFound, "not_found", "Commande introuvable.")
		return
	}
	if err != nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	if detail.Order.CustomerType == nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	writeCheckoutJSON(w, http.StatusOK, adminOrderDetailFromDomain(detail))
}

func parseAdminOrderID(value string) (int64, bool) {
	return parseAdminPositiveInt(value, int64(^uint64(0)>>1))
}

func adminOrderDetailFromDomain(detail OrderDetail) adminOrderDetailDTO {
	order := detail.Order
	items := make([]adminOrderItemDTO, len(detail.Items))
	for index, item := range detail.Items {
		items[index] = adminOrderItemDTO{ID: strconv.FormatInt(item.ID, 10), ProductID: formatOptionalCheckoutID(item.ProductID), ProductReference: item.ProductReference, ProductName: item.ProductName, ProductDetail: copyCheckoutString(item.ProductDetail), ProductOrigin: copyCheckoutString(item.ProductOrigin), ProductUnit: item.ProductUnit, Quantity: item.Quantity.PostgreSQLString(), UnitPriceCents: int32(item.UnitPrice), VATRate: item.VATRate.PostgreSQLString(), LineHTExactCents: item.LineHTExact.PostgreSQLString(), LineTotalCents: item.LineTotal.PostgreSQLString(), CreatedAt: item.CreatedAt.UTC().Format(time.RFC3339Nano)}
	}
	events := make([]adminOrderEventDTO, len(detail.Events))
	for index, event := range detail.Events {
		events[index] = adminOrderEventDTO{ID: strconv.FormatInt(event.ID, 10), EventType: string(event.EventType), CreatedByUserID: formatOptionalCheckoutID(event.CreatedByUserID), CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339Nano), Item: adminOrderEventItemChangeFromDomain(event.Item)}
	}
	customerType := string(*order.CustomerType)
	return adminOrderDetailDTO{ID: strconv.FormatInt(order.ID, 10), OrderNumber: order.OrderNumber, CustomerUserID: strconv.FormatInt(order.CustomerUserID, 10), CompanyID: formatOptionalCheckoutID(order.CompanyID), CreatedByUserID: strconv.FormatInt(order.CreatedByUserID, 10), CustomerType: customerType, Status: string(order.Status), PaymentMode: string(order.PaymentMode), PaymentStatus: string(order.PaymentStatus), PlannedDeliveryDate: order.PlannedDeliveryDate.Format(time.DateOnly), Customer: adminOrderCustomerDTO{Number: copyCheckoutString(order.CustomerNumber), Name: copyCheckoutString(order.CustomerName), Email: copyCheckoutString(order.CustomerEmail), Phone: copyCheckoutString(order.CustomerPhone)}, DeliveryAddress: adminOrderAddressDTO{Address: order.DeliveryAddress, PostalCode: order.DeliveryPostalCode, Locality: order.DeliveryLocality, Country: order.DeliveryCountry}, Totals: adminOrderTotalsDTO{TotalHTExactCents: order.TotalHTExact.PostgreSQLString(), TotalHTCents: order.TotalHT.PostgreSQLString(), TotalVATCents: order.TotalVAT.PostgreSQLString(), CashRoundingCents: order.CashRounding.PostgreSQLString(), TotalTTCCents: order.TotalTTC.PostgreSQLString(), TTCRoundingPolicy: string(order.TTCRoundingPolicy)}, CreatedAt: order.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: order.UpdatedAt.UTC().Format(time.RFC3339Nano), Items: items, Events: events}
}

func adminOrderEventItemChangeFromDomain(item *OrderEventItemChange) *adminOrderEventItemChangeDTO {
	if item == nil {
		return nil
	}
	return &adminOrderEventItemChangeDTO{
		OrderItemID:    strconv.FormatInt(item.OrderItemID, 10),
		ProductID:      strconv.FormatInt(item.ProductID, 10),
		Reference:      item.ProductReference,
		Name:           item.ProductName,
		QuantityBefore: formatOptionalEventQuantity(item.QuantityBefore),
		QuantityAfter:  formatOptionalEventQuantity(item.QuantityAfter),
	}
}

func formatOptionalEventQuantity(quantity *Quantity) *string {
	if quantity == nil {
		return nil
	}
	formatted := quantity.PostgreSQLString()
	return &formatted
}
