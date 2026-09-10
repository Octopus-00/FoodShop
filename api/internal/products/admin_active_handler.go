package products

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"foodshop/api/internal/catalogaudience"
)

type adminActiveService interface {
	SetAdminProductActive(context.Context, int64, bool, time.Time) (AdminActiveResult, error)
}
type adminAudienceActiveService interface {
	SetAdminProductActiveForAudience(context.Context, catalogaudience.Audience, int64, bool, time.Time) (AdminActiveResult, error)
}

type adminActiveRequest struct {
	ExpectedUpdatedAt string `json:"expected_updated_at"`
}

func (h *Handler) ActivateAdmin(w http.ResponseWriter, r *http.Request) { h.setAdminActive(w, r, true) }
func (h *Handler) DeactivateAdmin(w http.ResponseWriter, r *http.Request) {
	h.setAdminActive(w, r, false)
}

func (h *Handler) setAdminActive(w http.ResponseWriter, r *http.Request, active bool) {
	setProductJSONHeaders(w)
	audience, audienceOK := parseAdminAudienceOnly(r)
	if !audienceOK {
		writeInvalidProductRequest(w)
		return
	}
	id, ok := parseProductID(r.PathValue("id"))
	if !ok {
		writeInvalidProductRequest(w)
		return
	}
	var request adminActiveRequest
	if !decodeProductJSON(w, r, &request) {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeInvalidProductRequest(w)
		return
	}
	service, ok := h.service.(adminActiveService)
	if !ok {
		writeProductError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	var result AdminActiveResult
	if audienceService, supported := h.service.(adminAudienceActiveService); supported {
		result, err = audienceService.SetAdminProductActiveForAudience(r.Context(), audience, id, active, expected)
	} else {
		result, err = service.SetAdminProductActive(r.Context(), id, active, expected)
	}
	if err != nil {
		switch {
		case errors.Is(err, ErrProductVersionConflict), errors.Is(err, ErrProductStateConflict):
			writeProductError(w, 409, "stale_product", "Le produit a été modifié entre-temps.")
		default:
			writeProductServiceError(w, err)
		}
		return
	}
	writeProductJSON(w, http.StatusOK, struct {
		ID        string `json:"id"`
		Active    bool   `json:"active"`
		UpdatedAt string `json:"updated_at"`
	}{strconv.FormatInt(result.ID, 10), result.Active, result.UpdatedAt.UTC().Format(time.RFC3339Nano)})
}
