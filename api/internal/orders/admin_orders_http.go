package orders

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

type adminOrderDTO struct {
	ID                  string  `json:"id"`
	OrderNumber         string  `json:"order_number"`
	CustomerType        string  `json:"customer_type"`
	CustomerDisplayName string  `json:"customer_display_name"`
	CompanyName         *string `json:"company_name"`
	Status              string  `json:"status"`
	PaymentMode         string  `json:"payment_mode"`
	PaymentStatus       string  `json:"payment_status"`
	TotalTTCCents       string  `json:"total_ttc_cents"`
	CreatedAt           string  `json:"created_at"`
	PlannedDeliveryDate string  `json:"planned_delivery_date"`
}

type adminOrdersEnvelope struct {
	Items []adminOrderDTO `json:"items"`
	Page  int             `json:"page"`
	Limit int             `json:"limit"`
	Total string          `json:"total"`
}

func (handler *Handler) ListAdminOrders(w http.ResponseWriter, r *http.Request) {
	filter, ok := parseAdminOrderQuery(r.URL.RawQuery)
	if !ok || handler.adminOrders == nil {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	page, err := handler.adminOrders.ListAdminOrders(r.Context(), filter)
	if errors.Is(err, ErrInvalidAdminOrderFilter) {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if err != nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	items := make([]adminOrderDTO, len(page.Items))
	for i, item := range page.Items {
		items[i] = adminOrderDTO{
			ID: strconv.FormatInt(item.ID, 10), OrderNumber: item.OrderNumber,
			CustomerType: item.CustomerType, CustomerDisplayName: item.CustomerDisplayName,
			CompanyName: item.CompanyName, Status: string(item.Status),
			PaymentMode: string(item.PaymentMode), PaymentStatus: string(item.PaymentStatus),
			TotalTTCCents: item.TotalTTC.PostgreSQLString(), CreatedAt: item.CreatedAt.Format("2006-01-02T15:04:05.999999999Z07:00"),
			PlannedDeliveryDate: item.PlannedDeliveryDate.Format("2006-01-02"),
		}
	}
	writeCheckoutJSON(w, http.StatusOK, adminOrdersEnvelope{Items: items, Page: page.Page, Limit: page.Limit, Total: strconv.FormatInt(page.Total, 10)})
}

func parseAdminOrderQuery(raw string) (AdminOrderFilter, bool) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return AdminOrderFilter{}, false
	}
	for key, values := range query {
		if (key != "page" && key != "limit" && key != "status") || len(values) != 1 {
			return AdminOrderFilter{}, false
		}
	}
	filter := AdminOrderFilter{Page: 1, Limit: 40}
	if values, found := query["page"]; found {
		value, ok := parseAdminPositiveInt(values[0], int64(^uint(0)>>1))
		if !ok {
			return AdminOrderFilter{}, false
		}
		filter.Page = int(value)
	}
	if values, found := query["limit"]; found {
		value, ok := parseAdminPositiveInt(values[0], 100)
		if !ok {
			return AdminOrderFilter{}, false
		}
		filter.Limit = int(value)
	}
	if values, found := query["status"]; found {
		status := OrderStatus(values[0])
		if !validAdminOrderStatus(&status) {
			return AdminOrderFilter{}, false
		}
		filter.Status = &status
	}
	return filter, true
}

func parseAdminPositiveInt(value string, maximum int64) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}
	number, err := strconv.ParseInt(value, 10, 64)
	return number, err == nil && number > 0 && number <= maximum
}

func writeAdminOrdersError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
