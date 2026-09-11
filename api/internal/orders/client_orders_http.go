package orders

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"foodshop/api/internal/auth"
)

type ClientOrderReader interface {
	List(context.Context, ClientOrderIdentity, ClientOrderFilter) (ClientOrderPage, error)
	Get(context.Context, ClientOrderIdentity, int64) (ClientOrderDetail, error)
}

func (handler *Handler) WithClientOrders(reader ClientOrderReader) *Handler {
	handler.clientOrders = reader
	return handler
}

type clientOrderSummaryDTO struct {
	ID                  string `json:"id"`
	OrderNumber         string `json:"order_number"`
	CreatedAt           string `json:"created_at"`
	PlannedDeliveryDate string `json:"planned_delivery_date"`
	Status              string `json:"status"`
	PaymentMode         string `json:"payment_mode"`
	PaymentStatus       string `json:"payment_status"`
	TotalTTCCents       string `json:"total_ttc_cents"`
}

type clientOrderPageDTO struct {
	Items []clientOrderSummaryDTO `json:"items"`
	Page  int                     `json:"page"`
	Limit int                     `json:"limit"`
	Total string                  `json:"total"`
}

type clientOrderDetailDTO struct {
	ID                  string                     `json:"id"`
	OrderNumber         string                     `json:"order_number"`
	CreatedAt           string                     `json:"created_at"`
	PlannedDeliveryDate string                     `json:"planned_delivery_date"`
	Status              string                     `json:"status"`
	PaymentMode         string                     `json:"payment_mode"`
	PaymentStatus       string                     `json:"payment_status"`
	Customer            checkoutCustomerDTO        `json:"customer"`
	DeliveryAddress     checkoutDeliveryAddressDTO `json:"delivery_address"`
	Items               []clientOrderItemDTO       `json:"items"`
	Totals              checkoutTotalsDTO          `json:"totals"`
	Timeline            []clientOrderEventDTO      `json:"timeline"`
}

type clientOrderItemDTO struct {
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
}

type clientOrderEventDTO struct {
	EventType string `json:"event_type"`
	CreatedAt string `json:"created_at"`
}

func (handler *Handler) ListMyOrders(w http.ResponseWriter, r *http.Request) {
	filter, ok := parseClientOrderQuery(r.URL.RawQuery)
	if !ok {
		writeClientOrderError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	identity, ok := clientOrderIdentity(r)
	if !ok || handler.clientOrders == nil {
		writeClientOrderError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	page, err := handler.clientOrders.List(r.Context(), identity, filter)
	if writeClientOrderServiceError(w, err) {
		return
	}
	items := make([]clientOrderSummaryDTO, len(page.Items))
	for index, item := range page.Items {
		items[index] = clientOrderSummaryFromDomain(item)
	}
	writeCheckoutJSON(w, http.StatusOK, clientOrderPageDTO{Items: items, Page: page.Page, Limit: page.Limit, Total: strconv.FormatInt(page.Total, 10)})
}

func (handler *Handler) GetMyOrder(w http.ResponseWriter, r *http.Request) {
	id, err := parseCheckoutHTTPID(r.PathValue("id"))
	if err != nil {
		writeClientOrderError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	identity, ok := clientOrderIdentity(r)
	if !ok || handler.clientOrders == nil {
		writeClientOrderError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	detail, err := handler.clientOrders.Get(r.Context(), identity, id)
	if writeClientOrderServiceError(w, err) {
		return
	}
	writeCheckoutJSON(w, http.StatusOK, clientOrderDetailFromDomain(detail))
}

func clientOrderIdentity(r *http.Request) (ClientOrderIdentity, bool) {
	identity, ok := auth.IdentityFromContext(r.Context())
	return ClientOrderIdentity{UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType}, ok
}

func parseClientOrderQuery(raw string) (ClientOrderFilter, bool) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return ClientOrderFilter{}, false
	}
	for key, values := range query {
		if (key != "page" && key != "limit") || len(values) != 1 {
			return ClientOrderFilter{}, false
		}
	}
	filter := ClientOrderFilter{Page: 1, Limit: 40}
	if values, found := query["page"]; found {
		value, valid := parseAdminPositiveInt(values[0], int64(^uint(0)>>1))
		if !valid {
			return ClientOrderFilter{}, false
		}
		filter.Page = int(value)
	}
	if values, found := query["limit"]; found {
		value, valid := parseAdminPositiveInt(values[0], 100)
		if !valid {
			return ClientOrderFilter{}, false
		}
		filter.Limit = int(value)
	}
	return filter, true
}

func writeClientOrderServiceError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrInvalidClientOrderFilter):
		writeClientOrderError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
	case errors.Is(err, ErrOrderNotFound):
		writeClientOrderError(w, http.StatusNotFound, "not_found", "Commande introuvable.")
	case errors.Is(err, ErrClientOrdersForbidden):
		writeClientOrderError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	default:
		writeClientOrderError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
	return true
}

func writeClientOrderError(w http.ResponseWriter, status int, code, message string) {
	writeAdminOrdersError(w, status, code, message)
}

func clientOrderSummaryFromDomain(item ClientOrderSummary) clientOrderSummaryDTO {
	return clientOrderSummaryDTO{ID: strconv.FormatInt(item.ID, 10), OrderNumber: item.OrderNumber,
		CreatedAt: item.CreatedAt.UTC().Format(time.RFC3339Nano), PlannedDeliveryDate: item.PlannedDeliveryDate.Format(time.DateOnly),
		Status: string(item.Status), PaymentMode: string(item.PaymentMode), PaymentStatus: string(item.PaymentStatus),
		TotalTTCCents: item.TotalTTC.PostgreSQLString()}
}

func clientOrderDetailFromDomain(detail ClientOrderDetail) clientOrderDetailDTO {
	order := detail.Order
	items := make([]clientOrderItemDTO, len(detail.Items))
	for index, item := range detail.Items {
		items[index] = clientOrderItemDTO{ProductReference: item.ProductReference, ProductName: item.ProductName,
			ProductDetail: copyCheckoutString(item.ProductDetail), ProductOrigin: copyCheckoutString(item.ProductOrigin),
			ProductUnit: item.ProductUnit, Quantity: item.Quantity.PostgreSQLString(), UnitPriceCents: int32(item.UnitPrice),
			VATRate: item.VATRate.PostgreSQLString(), LineHTExactCents: item.LineHTExact.PostgreSQLString(),
			LineTotalCents: item.LineTotal.PostgreSQLString()}
	}
	timeline := make([]clientOrderEventDTO, len(detail.Events))
	for index, event := range detail.Events {
		timeline[index] = clientOrderEventDTO{EventType: string(event.EventType), CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339Nano)}
	}
	return clientOrderDetailDTO{ID: strconv.FormatInt(order.ID, 10), OrderNumber: order.OrderNumber,
		CreatedAt: order.CreatedAt.UTC().Format(time.RFC3339Nano), PlannedDeliveryDate: order.PlannedDeliveryDate.Format(time.DateOnly),
		Status: string(order.Status), PaymentMode: string(order.PaymentMode), PaymentStatus: string(order.PaymentStatus),
		Customer:        checkoutCustomerDTO{Number: copyCheckoutString(order.CustomerNumber), Name: copyCheckoutString(order.CustomerName), Email: copyCheckoutString(order.CustomerEmail), Phone: copyCheckoutString(order.CustomerPhone)},
		DeliveryAddress: checkoutDeliveryAddressDTO{Address: order.DeliveryAddress, PostalCode: order.DeliveryPostalCode, Locality: order.DeliveryLocality, Country: order.DeliveryCountry},
		Items:           items, Totals: checkoutTotalsDTO{TotalHTExactCents: order.TotalHTExact.PostgreSQLString(),
			TotalHTCents: order.TotalHT.PostgreSQLString(), TotalVATCents: order.TotalVAT.PostgreSQLString(),
			CashRoundingCents: order.CashRounding.PostgreSQLString(), TotalTTCCents: order.TotalTTC.PostgreSQLString(),
			TTCRoundingPolicy: string(order.TTCRoundingPolicy)}, Timeline: timeline}
}
