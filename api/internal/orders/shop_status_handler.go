package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/sessions"
)

type ShopStatusProcessor interface {
	Status(context.Context, sessions.Identity, *int64) (CompanyShopStatus, error)
	AuthorizeCatalog(context.Context, sessions.Identity, *int64) error
}

type ShopStatusHandler struct{ service ShopStatusProcessor }

func NewShopStatusHandler(service ShopStatusProcessor) *ShopStatusHandler {
	return &ShopStatusHandler{service: service}
}

func (handler *ShopStatusHandler) Get(w http.ResponseWriter, r *http.Request) {
	identity, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeShopError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	companyID, err := shopStatusCompanyID(r.URL.RawQuery)
	if err != nil {
		writeShopError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return
	}
	status, err := handler.service.Status(r.Context(), identity, companyID)
	if err != nil {
		writeShopAccessError(w, err)
		return
	}
	writeShopJSON(w, http.StatusOK, struct {
		Open     bool   `json:"open"`
		Timezone string `json:"timezone"`
	}{status.Open, status.Timezone})
}

func (handler *ShopStatusHandler) RequireCatalogAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := auth.IdentityFromContext(r.Context())
		if !ok {
			writeShopError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
		companyID, err := shopCompanyID(r.URL.RawQuery)
		if err != nil {
			writeShopError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
			return
		}
		if err = handler.service.AuthorizeCatalog(r.Context(), identity, companyID); err != nil {
			writeShopAccessError(w, err)
			return
		}
		audience, err := catalogaudience.Resolve(identity, companyID)
		if err != nil {
			writeShopError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
			return
		}
		next.ServeHTTP(w, r.WithContext(catalogaudience.WithContext(r.Context(), audience)))
	})
}

func shopCompanyID(rawQuery string) (*int64, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil, ErrInvalidCheckoutCompany
	}
	values, present := query["company_id"]
	if !present {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, ErrInvalidCheckoutCompany
	}
	id, ok := parseShopCanonicalPositiveID(values[0])
	if !ok {
		return nil, ErrInvalidCheckoutCompany
	}
	return &id, nil
}

func shopStatusCompanyID(rawQuery string) (*int64, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil || len(query) > 1 {
		return nil, ErrInvalidCheckoutCompany
	}
	for key := range query {
		if key != "company_id" {
			return nil, ErrInvalidCheckoutCompany
		}
	}
	return shopCompanyID(rawQuery)
}

func parseShopCanonicalPositiveID(value string) (int64, bool) {
	if value == "" || value == "0" || (len(value) > 1 && value[0] == '0') {
		return 0, false
	}
	for index := range value {
		if value[index] < '0' || value[index] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func writeShopAccessError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrCompanyContextRequired):
		writeShopError(w, http.StatusBadRequest, "company_context_required", "Un contexte Company est requis.")
	case errors.Is(err, ErrCompanyContextNotAllowed):
		writeShopError(w, http.StatusBadRequest, "company_context_not_applicable", "Le contexte Company ne s'applique pas.")
	case errors.Is(err, ErrCompanyShopAccessDenied):
		writeShopError(w, http.StatusForbidden, "forbidden", "Accès interdit.")
	case errors.Is(err, ErrCompanyShopClosed):
		writeShopError(w, http.StatusConflict, "company_shop_closed", "Le Shop Company est actuellement fermé.")
	default:
		writeShopError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
	}
}

func writeShopError(w http.ResponseWriter, status int, code, message string) {
	writeShopJSON(w, status, struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{Error: struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{code, message}})
}

func writeShopJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
