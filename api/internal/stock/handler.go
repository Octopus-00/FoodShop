package stock

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

type Handler struct {
	reader    Reader
	adjuster  Adjuster
	movements MovementReader
}

func (handler *Handler) WithMovementReader(reader MovementReader) *Handler {
	handler.movements = reader
	return handler
}

func NewHandler(reader Reader, adjusters ...Adjuster) *Handler {
	handler := &Handler{reader: reader}
	if len(adjusters) > 0 {
		handler.adjuster = adjusters[0]
	}
	return handler
}
func (handler *Handler) List(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(r.URL.RawQuery)
	if !ok {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	page, err := handler.reader.List(r.Context(), query)
	if errors.Is(err, ErrInvalidQuery) {
		writeError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	if err != nil {
		writeError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	items := make([]itemDTO, len(page.Items))
	for i, item := range page.Items {
		items[i] = itemDTO{strconv.FormatInt(item.ProductID, 10), item.Reference, item.Name, item.Unit, item.Quantity, item.MinimumStock, item.Critical}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(pageDTO{items, page.Page, page.Limit, strconv.FormatInt(page.Total, 10)})
}
func parseQuery(raw string) (Query, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return Query{}, false
	}
	for key, list := range values {
		if (key != "page" && key != "limit" && key != "critical" && key != "q") || len(list) != 1 {
			return Query{}, false
		}
	}
	query := Query{Page: 1, Limit: 40}
	if value, ok := values["page"]; ok {
		parsed, valid := positiveInt(value[0], int64(^uint(0)>>1))
		if !valid {
			return Query{}, false
		}
		query.Page = int(parsed)
	}
	if value, ok := values["limit"]; ok {
		parsed, valid := positiveInt(value[0], 100)
		if !valid {
			return Query{}, false
		}
		query.Limit = int(parsed)
	}
	if value, ok := values["critical"]; ok {
		if value[0] != "true" {
			return Query{}, false
		}
		query.CriticalOnly = true
	}
	if value, ok := values["q"]; ok {
		if value[0] == "" || len([]rune(value[0])) > 100 {
			return Query{}, false
		}
		query.Search = value[0]
	}
	return query, true
}
func positiveInt(value string, max int64) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	return parsed, err == nil && parsed > 0 && parsed <= max
}

type itemDTO struct {
	ProductID    string  `json:"product_id"`
	Reference    string  `json:"reference"`
	Name         string  `json:"name"`
	Unit         string  `json:"unit"`
	Quantity     *string `json:"quantity"`
	MinimumStock string  `json:"minimum_stock"`
	Critical     bool    `json:"critical"`
}
type pageDTO struct {
	Items []itemDTO `json:"items"`
	Page  int       `json:"page"`
	Limit int       `json:"limit"`
	Total string    `json:"total"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]map[string]string{"error": {"code": code, "message": message}})
}
