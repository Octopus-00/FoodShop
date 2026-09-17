package orders

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteCheckoutServiceErrorMapping(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "invalid_idempotency", err: ErrInvalidIdempotencyKey, status: 400, code: "invalid_request"},
		{name: "empty_items", err: ErrEmptyOrderItems, status: 400, code: "invalid_request"},
		{name: "too_many_items", err: ErrTooManyItems, status: 400, code: "invalid_request"},
		{name: "invalid_product", err: ErrInvalidProductID, status: 400, code: "invalid_request"},
		{name: "duplicate_product", err: ErrDuplicateCheckoutProduct, status: 400, code: "invalid_request"},
		{name: "invalid_company", err: ErrInvalidCheckoutCompany, status: 400, code: "invalid_request"},
		{name: "quantity_syntax", err: ErrInvalidQuantitySyntax, status: 400, code: "invalid_request"},
		{name: "quantity_non_positive", err: ErrNonPositiveQuantity, status: 400, code: "invalid_request"},
		{name: "quantity_precision", err: ErrQuantityPrecision, status: 400, code: "invalid_request"},
		{name: "quantity_range", err: ErrQuantityOutOfRange, status: 400, code: "invalid_request"},
		{name: "fractional_quantity", err: ErrFractionalQuantity, status: 400, code: "invalid_request"},
		{name: "http_id", err: errInvalidCheckoutHTTPID, status: 400, code: "invalid_request"},
		{name: "customer_not_found", err: ErrCustomerNotFound, status: 403, code: "forbidden"},
		{name: "customer_inactive", err: ErrCustomerInactive, status: 403, code: "forbidden"},
		{name: "company_inactive", err: ErrCompanyInactive, status: 403, code: "forbidden"},
		{name: "permission_inactive", err: ErrEmployeePermissionInactive, status: 403, code: "forbidden"},
		{name: "permission_missing", err: ErrEmployeePermissionNotFound, status: 403, code: "forbidden"},
		{name: "invalid_role", err: ErrInvalidCustomerRole, status: 403, code: "forbidden"},
		{name: "company_not_found", err: ErrCompanyNotFound, status: 404, code: "not_found"},
		{name: "product_not_found", err: ErrProductNotFound, status: 404, code: "not_found"},
		{name: "idempotency_conflict", err: ErrIdempotencyConflict, status: 409, code: "conflict"},
		{name: "product_inactive", err: ErrProductInactive, status: 409, code: "conflict"},
		{name: "stock_missing", err: ErrStockNotFound, status: 409, code: "conflict"},
		{name: "stock_insufficient", err: ErrInsufficientStock, status: 409, code: "conflict"},
		{name: "company_shop_closed", err: ErrCompanyShopClosed, status: 409, code: "company_shop_closed"},
		{name: "profile", err: ErrIncompleteCustomerProfile, status: 422, code: "unprocessable_order"},
		{name: "address", err: ErrIncompleteDeliveryAddress, status: 422, code: "unprocessable_order"},
		{name: "minimum", err: ErrMinimumOrderAmount, status: 422, code: "unprocessable_order"},
		{name: "unsupported_product_unit", err: ErrUnsupportedProductUnit, status: 422, code: "unprocessable_order"},
		{name: "invalid_package_weight", err: ErrInvalidPackageWeight, status: 422, code: "unprocessable_order"},
		{name: "identity", err: ErrInvalidCheckoutIdentity, status: 500, code: "internal_error"},
		{name: "delivery_missing", err: ErrDeliveryConfigurationMissing, status: 500, code: "internal_error"},
		{name: "delivery_invalid", err: ErrInvalidDeliveryConfiguration, status: 500, code: "internal_error"},
		{name: "reconciliation", err: ErrIdempotencyReconciliationFailed, status: 500, code: "internal_error"},
		{name: "number_retries", err: ErrOrderNumberRetriesExhausted, status: 500, code: "internal_error"},
		{name: "unit_price", err: ErrInvalidUnitPrice, status: 500, code: "internal_error"},
		{name: "vat_syntax", err: ErrInvalidVATRateSyntax, status: 500, code: "internal_error"},
		{name: "vat_negative", err: ErrNegativeVATRate, status: 500, code: "internal_error"},
		{name: "vat_precision", err: ErrVATRatePrecision, status: 500, code: "internal_error"},
		{name: "vat_range", err: ErrVATRateOutOfRange, status: 500, code: "internal_error"},
		{name: "exact_range", err: ErrExactAmountOutOfRange, status: 500, code: "internal_error"},
		{name: "cents_range", err: ErrCentsOutOfRange, status: 500, code: "internal_error"},
		{name: "empty_priced", err: ErrEmptyPricedLines, status: 500, code: "internal_error"},
		{name: "unknown_unit", err: ErrUnknownUnit, status: 500, code: "internal_error"},
		{name: "unknown", err: errors.New("postgres secret details"), status: 500, code: "internal_error"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeCheckoutServiceError(recorder, test.err)
			assertCheckoutErrorResponse(t, recorder, test.status, test.code)
			if strings.Contains(recorder.Body.String(), test.err.Error()) {
				t.Fatalf("response exposes error %q: %s", test.err, recorder.Body.String())
			}
		})
	}
}

func TestWriteCheckoutServiceErrorRecognizesWrappedCause(t *testing.T) {
	recorder := httptest.NewRecorder()
	private := errors.New("private database context")
	wrapped := fmt.Errorf("operation failed: %w", errors.Join(private, ErrInsufficientStock))
	writeCheckoutServiceError(recorder, wrapped)
	assertCheckoutErrorResponse(t, recorder, http.StatusConflict, "conflict")
	if strings.Contains(recorder.Body.String(), private.Error()) {
		t.Fatalf("response exposes wrapped cause: %s", recorder.Body.String())
	}
}

func assertCheckoutErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, status, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", recorder.Header().Get("Content-Type"))
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", recorder.Header().Get("Cache-Control"))
	}
	var response checkoutErrorEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON response: %v; body = %s", err, recorder.Body.String())
	}
	if response.Error.Code != code || response.Error.Message == "" {
		t.Fatalf("response = %#v, want code %q and public message", response, code)
	}
}
