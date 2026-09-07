package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
)

type Provider interface {
	Get(context.Context) (Dashboard, error)
}
type Handler struct{ provider Provider }

func NewHandler(provider Provider) *Handler { return &Handler{provider: provider} }

func (handler *Handler) Get(w http.ResponseWriter, r *http.Request) {
	result, err := handler.provider.Get(r.Context())
	if err != nil {
		writeError(w)
		return
	}
	recent := make([]recentOrderDTO, len(result.RecentOrders))
	for i, item := range result.RecentOrders {
		recent[i] = recentOrderDTO{strconv.FormatInt(item.ID, 10), item.OrderNumber, item.CustomerDisplayName, item.CustomerType, item.TotalTTCCents, item.Status, item.CreatedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")}
	}
	statuses := make([]statusCountDTO, len(result.OrdersByStatus))
	for i, item := range result.OrdersByStatus {
		statuses[i] = statusCountDTO{item.Status, strconv.FormatInt(item.Count, 10)}
	}
	critical := make([]criticalStockDTO, len(result.CriticalStock))
	for i, item := range result.CriticalStock {
		critical[i] = criticalStockDTO{strconv.FormatInt(item.ID, 10), item.Reference, item.Name, item.Unit, item.Quantity, item.MinimumStock}
	}
	response := responseDTO{summaryDTO{strconv.FormatInt(result.Summary.PendingOrders, 10), strconv.FormatInt(result.Summary.ActiveProducts, 10), strconv.FormatInt(result.Summary.CriticalStockProducts, 10), strconv.FormatInt(result.Summary.ActivePromotions, 10), strconv.FormatInt(result.Summary.ActiveUsers, 10)}, recent, statuses, critical}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(response)
}

type summaryDTO struct {
	PendingOrders         string `json:"pending_orders"`
	ActiveProducts        string `json:"active_products"`
	CriticalStockProducts string `json:"critical_stock_products"`
	ActivePromotions      string `json:"active_promotions"`
	ActiveUsers           string `json:"active_users"`
}
type recentOrderDTO struct {
	ID                  string `json:"id"`
	OrderNumber         string `json:"order_number"`
	CustomerDisplayName string `json:"customer_display_name"`
	CustomerType        string `json:"customer_type"`
	TotalTTCCents       string `json:"total_ttc_cents"`
	Status              string `json:"status"`
	CreatedAt           string `json:"created_at"`
}
type statusCountDTO struct {
	Status string `json:"status"`
	Count  string `json:"count"`
}
type criticalStockDTO struct {
	ID           string  `json:"id"`
	Reference    string  `json:"reference"`
	Name         string  `json:"name"`
	Unit         string  `json:"unit"`
	Quantity     *string `json:"quantity"`
	MinimumStock string  `json:"minimum_stock"`
}
type responseDTO struct {
	Summary        summaryDTO         `json:"summary"`
	RecentOrders   []recentOrderDTO   `json:"recent_orders"`
	OrdersByStatus []statusCountDTO   `json:"orders_by_status"`
	CriticalStock  []criticalStockDTO `json:"critical_stock"`
}

func writeError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]map[string]string{"error": {"code": "internal_error", "message": "Une erreur interne est survenue."}})
}
