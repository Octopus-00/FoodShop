package packaging

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
)

type ActiveTypeLister interface {
	ListActive(context.Context) ([]Type, error)
}

type Handler struct {
	types  ActiveTypeLister
	ledger LedgerManager
}

func NewHandler(types ActiveTypeLister) *Handler { return &Handler{types: types} }

func (handler *Handler) WithLedger(ledger LedgerManager) *Handler {
	handler.ledger = ledger
	return handler
}

type typeDTO struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	UnitValueCents int32  `json:"unit_value_cents"`
	Active         bool   `json:"active"`
	SortOrder      int32  `json:"sort_order"`
}

// ListActive expose la liste de saisie Admin sans transformer les BIGINT en
// nombres JSON, afin que le navigateur conserve chaque identifiant exactement.
func (handler *Handler) ListActive(w http.ResponseWriter, r *http.Request) {
	types, err := handler.types.ListActive(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	items := make([]typeDTO, len(types))
	for index, item := range types {
		items[index] = typeDTO{ID: strconv.FormatInt(item.ID, 10), Name: item.Name, UnitValueCents: item.UnitValueCents, Active: item.Active, SortOrder: item.SortOrder}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(struct {
		Items []typeDTO `json:"items"`
	}{Items: items})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{Error: struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Code: code, Message: message}})
}
