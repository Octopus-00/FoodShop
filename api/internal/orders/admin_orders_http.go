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

type adminOrdersCursorEnvelope struct {
	Items          []adminOrderDTO `json:"items"`
	Limit          int             `json:"limit"`
	NextCursor     *string         `json:"next_cursor"`
	PreviousCursor *string         `json:"previous_cursor"`
	HasNext        bool            `json:"has_next"`
	HasPrevious    bool            `json:"has_previous"`
}

type adminOrderListRequest struct {
	Filter     AdminOrderFilter
	CursorMode bool
	Cursor     string
}

// Le même endpoint propose deux contrats exclusifs : page/limit pour la
// navigation numérotée, ou un curseur opaque pour avancer de façon stable dans
// un ensemble qui peut recevoir de nouvelles commandes entre deux requêtes.
func (handler *Handler) ListAdminOrders(w http.ResponseWriter, r *http.Request) {
	request, err := parseAdminOrderQuery(r.URL.RawQuery)
	if errors.Is(err, ErrInvalidAdminOrderFilter) || handler.adminOrders == nil {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if err != nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	if request.CursorMode {
		handler.listAdminOrdersCursor(w, r, request)
		return
	}
	page, err := handler.adminOrders.ListAdminOrders(r.Context(), request.Filter)
	if errors.Is(err, ErrInvalidAdminOrderFilter) {
		writeAdminOrdersError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if err != nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	writeCheckoutJSON(w, http.StatusOK, adminOrdersEnvelope{Items: adminOrderDTOs(page.Items), Page: page.Page, Limit: page.Limit, Total: strconv.FormatInt(page.Total, 10)})
}

func (handler *Handler) listAdminOrdersCursor(w http.ResponseWriter, r *http.Request, request adminOrderListRequest) {
	lister, ok := handler.adminOrders.(AdminOrderCursorLister)
	if !ok {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	filter := AdminOrderCursorFilter{
		Limit: request.Filter.Limit, Status: request.Filter.Status, Query: request.Filter.Query,
		CustomerType: request.Filter.CustomerType, CreatedFrom: request.Filter.CreatedFrom, CreatedTo: request.Filter.CreatedTo,
		Direction: AdminOrderCursorNext,
	}
	if request.Cursor != "" {
		position, direction, err := decodeAdminOrderCursor(request.Cursor, filter)
		if err != nil {
			writeAdminOrdersError(w, http.StatusBadRequest, "validation_error", "Curseur invalide.")
			return
		}
		filter.Anchor, filter.Direction = &position, direction
	}
	page, err := lister.ListAdminOrdersCursor(r.Context(), filter)
	if errors.Is(err, ErrInvalidAdminOrderFilter) {
		writeAdminOrdersError(w, http.StatusBadRequest, "validation_error", "Requête invalide.")
		return
	}
	if err != nil {
		writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	response := adminOrdersCursorEnvelope{Items: adminOrderDTOs(page.Items), Limit: page.Limit, HasNext: page.HasNext, HasPrevious: page.HasPrevious}
	if len(page.Items) > 0 {
		if page.HasNext {
			last := page.Items[len(page.Items)-1]
			cursor, err := encodeAdminOrderCursor(AdminOrderCursorPosition{CreatedAt: last.CreatedAt, ID: last.ID}, AdminOrderCursorNext, filter)
			if err != nil {
				writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
				return
			}
			response.NextCursor = &cursor
		}
		if page.HasPrevious {
			first := page.Items[0]
			cursor, err := encodeAdminOrderCursor(AdminOrderCursorPosition{CreatedAt: first.CreatedAt, ID: first.ID}, AdminOrderCursorPrevious, filter)
			if err != nil {
				writeAdminOrdersError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
				return
			}
			response.PreviousCursor = &cursor
		}
	}
	writeCheckoutJSON(w, http.StatusOK, response)
}

func adminOrderDTOs(summaries []AdminOrderSummary) []adminOrderDTO {
	items := make([]adminOrderDTO, len(summaries))
	for i, item := range summaries {
		items[i] = adminOrderDTO{
			ID: strconv.FormatInt(item.ID, 10), OrderNumber: item.OrderNumber,
			CustomerType: item.CustomerType, CustomerDisplayName: item.CustomerDisplayName,
			CompanyName: item.CompanyName, Status: string(item.Status),
			PaymentMode: string(item.PaymentMode), PaymentStatus: string(item.PaymentStatus),
			TotalTTCCents: item.TotalTTC.PostgreSQLString(), CreatedAt: item.CreatedAt.Format("2006-01-02T15:04:05.999999999Z07:00"),
			PlannedDeliveryDate: item.PlannedDeliveryDate.Format("2006-01-02"),
		}
	}
	return items
}

// La query est fermée et chaque clé doit apparaître exactement une fois. Le
// mode cursor interdit page ; les filtres restants sont validés avant d'être
// liés au curseur, afin qu'un curseur ne puisse pas être rejoué sur une autre vue.
func parseAdminOrderQuery(raw string) (adminOrderListRequest, error) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
	}
	for key, values := range query {
		if (key != "page" && key != "limit" && key != "status" && key != "q" && key != "mode" && key != "cursor" &&
			key != "customer_type" && key != "created_from" && key != "created_to") || len(values) != 1 {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
	}
	request := adminOrderListRequest{Filter: AdminOrderFilter{Page: 1, Limit: 40}}
	if values, found := query["mode"]; found {
		if values[0] != "cursor" {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.CursorMode = true
	}
	if values, found := query["cursor"]; found {
		if !request.CursorMode || values[0] == "" {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Cursor = values[0]
	}
	if request.CursorMode {
		if _, found := query["page"]; found {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
	}
	if values, found := query["page"]; found {
		value, ok := parseAdminPositiveInt(values[0], int64(^uint(0)>>1))
		if !ok {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.Page = int(value)
	}
	if values, found := query["limit"]; found {
		value, ok := parseAdminPositiveInt(values[0], 100)
		if !ok {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.Limit = int(value)
	}
	if values, found := query["status"]; found {
		status := OrderStatus(values[0])
		if !validAdminOrderStatus(&status) {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.Status = &status
	}
	if values, found := query["q"]; found {
		canonical, ok := canonicalAdminOrderQuery(values[0])
		if !ok {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.Query = canonical
	}
	if values, found := query["customer_type"]; found {
		customerType := OrderCustomerType(values[0])
		if !validAdminOrderCustomerType(&customerType) {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.CustomerType = &customerType
	}
	if values, found := query["created_from"]; found {
		if values[0] == "" {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.CreatedFrom = values[0]
	}
	if values, found := query["created_to"]; found {
		if values[0] == "" {
			return adminOrderListRequest{}, ErrInvalidAdminOrderFilter
		}
		request.Filter.CreatedTo = values[0]
	}
	if _, _, err := adminOrderDateBounds(request.Filter.CreatedFrom, request.Filter.CreatedTo); err != nil {
		return adminOrderListRequest{}, err
	}
	return request, nil
}

// Le parseur accepte uniquement des chiffres ASCII sans zéro initial et borne
// la valeur selon son usage (page, limit ou capacité de int sur la plateforme).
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

// Les détails techniques ne sont jamais sérialisés : code reste la valeur
// machine stable et message la seule description destinée à l'interface.
func writeAdminOrdersError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
