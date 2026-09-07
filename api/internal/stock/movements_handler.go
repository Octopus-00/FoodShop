package stock

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type movementOrderDTO struct {
	ID          string `json:"id"`
	OrderNumber string `json:"order_number"`
}

type movementDTO struct {
	ID               string            `json:"id"`
	ProductID        *string           `json:"product_id"`
	ProductReference string            `json:"product_reference"`
	ProductName      string            `json:"product_name"`
	MovementType     string            `json:"movement_type"`
	Quantity         string            `json:"quantity"`
	QuantityBefore   string            `json:"quantity_before"`
	QuantityAfter    string            `json:"quantity_after"`
	Reason           *string           `json:"reason"`
	CreatedBy        *string           `json:"created_by"`
	ActorName        *string           `json:"actor_name"`
	ActorEmail       *string           `json:"actor_email"`
	CreatedAt        string            `json:"created_at"`
	OrderItemID      *string           `json:"order_item_id"`
	Order            *movementOrderDTO `json:"order"`
}

type movementPageDTO struct {
	Items []movementDTO `json:"items"`
	Page  int           `json:"page"`
	Limit int           `json:"limit"`
	Total string        `json:"total"`
}

func (handler *Handler) ListMovements(w http.ResponseWriter, r *http.Request) {
	query, ok := parseMovementQuery(r.URL.RawQuery)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if handler.movements == nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	page, err := handler.movements.ListMovements(r.Context(), query)
	if errors.Is(err, ErrInvalidQuery) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	items := make([]movementDTO, len(page.Items))
	for index, movement := range page.Items {
		items[index] = movementDTO{ID: strconv.FormatInt(movement.ID, 10), ProductID: formatMovementID(movement.ProductID), CreatedBy: formatMovementID(movement.CreatedBy), OrderItemID: formatMovementID(movement.OrderItemID), ProductReference: movement.ProductReference, ProductName: movement.ProductName, MovementType: movement.MovementType, Quantity: movement.Quantity, QuantityBefore: movement.QuantityBefore, QuantityAfter: movement.QuantityAfter, Reason: movement.Reason, ActorName: movement.ActorName, ActorEmail: movement.ActorEmail, CreatedAt: movement.CreatedAt.UTC().Format(time.RFC3339Nano)}
		if movement.Order != nil {
			items[index].Order = &movementOrderDTO{ID: strconv.FormatInt(movement.Order.ID, 10), OrderNumber: movement.Order.OrderNumber}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(movementPageDTO{Items: items, Page: page.Page, Limit: page.Limit, Total: strconv.FormatInt(page.Total, 10)})
}

func parseMovementQuery(raw string) (MovementQuery, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return MovementQuery{}, false
	}
	for key, list := range values {
		if (key != "page" && key != "limit" && key != "type" && key != "product_id" && key != "q") || len(list) != 1 {
			return MovementQuery{}, false
		}
	}
	query := MovementQuery{Page: 1, Limit: 40}
	if value, exists := values["page"]; exists {
		parsed, valid := positiveInt(value[0], int64(^uint(0)>>1))
		if !valid {
			return MovementQuery{}, false
		}
		query.Page = int(parsed)
	}
	if value, exists := values["limit"]; exists {
		parsed, valid := positiveInt(value[0], 100)
		if !valid {
			return MovementQuery{}, false
		}
		query.Limit = int(parsed)
	}
	if value, exists := values["type"]; exists {
		if value[0] == "" || !validMovementType(value[0]) {
			return MovementQuery{}, false
		}
		query.Type = value[0]
	}
	if value, exists := values["product_id"]; exists {
		parsed, valid := parseProductID(value[0])
		if !valid {
			return MovementQuery{}, false
		}
		query.ProductID = &parsed
	}
	if value, exists := values["q"]; exists {
		if value[0] == "" || len([]rune(value[0])) > 100 {
			return MovementQuery{}, false
		}
		query.Search = value[0]
	}
	return query, true
}

func formatMovementID(value *int64) *string {
	if value == nil {
		return nil
	}
	formatted := strconv.FormatInt(*value, 10)
	return &formatted
}
