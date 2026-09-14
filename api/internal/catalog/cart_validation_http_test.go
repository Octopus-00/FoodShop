package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"foodshop/api/internal/catalogaudience"
)

type cartValidationHTTPDouble struct {
	*catalogHTTPServiceDouble
	result    CartValidationResult
	err       error
	audience  catalogaudience.Audience
	requested []CartValidationItem
}

func (s *cartValidationHTTPDouble) ValidateCart(_ context.Context, audience catalogaudience.Audience, requested []CartValidationItem) (CartValidationResult, error) {
	s.audience, s.requested = audience, requested
	return s.result, s.err
}

func TestCartValidationHandlerMapsExactIdentifiersAndPrices(t *testing.T) {
	product := catalogHTTPProduct(t, 9007199254740993)
	service := &cartValidationHTTPDouble{catalogHTTPServiceDouble: &catalogHTTPServiceDouble{}, result: CartValidationResult{
		Items: []CatalogProduct{product}, UnavailableProductIDs: []int64{math.MaxInt64},
	}}
	request := catalogTestRequest(http.MethodPost, "/catalog/cart/validate", strings.NewReader(
		`{"items":[{"product_id":"9007199254740993","quantity":"2.125"}]}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	NewHandler(service, nil).ValidateCart(response, request)
	if response.Code != 200 || service.audience != catalogaudience.Individual || len(service.requested) != 1 ||
		service.requested[0].ProductID != 9007199254740993 || service.requested[0].Quantity.PostgreSQLString() != "2.125" {
		t.Fatalf("status/audience/request=%d/%s/%+v body=%s", response.Code, service.audience, service.requested, response.Body.String())
	}
	var body struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Unavailable []string `json:"unavailable_product_ids"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Items[0].ID != "9007199254740993" || body.Unavailable[0] != "9223372036854775807" {
		t.Fatalf("body=%s error=%v", response.Body.String(), err)
	}
}

func TestCartValidationHandlerStrictRequestContract(t *testing.T) {
	tests := []struct {
		name, contentType, body, target string
		status                          int
	}{
		{"valid", "application/json", `{"items":[{"product_id":"1","quantity":"1"}]}`, "/catalog/cart/validate", 200},
		{"content type", "text/plain", `{}`, "/catalog/cart/validate", 415},
		{"unknown", "application/json", `{"items":[],"price":1}`, "/catalog/cart/validate", 400},
		{"duplicate", "application/json", `{"items":[],"items":[]}`, "/catalog/cart/validate", 400},
		{"item unknown", "application/json", `{"items":[{"product_id":"1","quantity":"1","price":1}]}`, "/catalog/cart/validate", 400},
		{"duplicate ID", "application/json", `{"items":[{"product_id":"1","quantity":"1"},{"product_id":"1","quantity":"2"}]}`, "/catalog/cart/validate", 400},
		{"noncanonical ID", "application/json", `{"items":[{"product_id":"01","quantity":"1"}]}`, "/catalog/cart/validate", 400},
		{"multiple documents", "application/json", `{"items":[]} {}`, "/catalog/cart/validate", 400},
		{"unknown query", "application/json", `{"items":[{"product_id":"1","quantity":"1"}]}`, "/catalog/cart/validate?x=1", 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &cartValidationHTTPDouble{catalogHTTPServiceDouble: &catalogHTTPServiceDouble{}, result: CartValidationResult{Items: []CatalogProduct{}, UnavailableProductIDs: []int64{}}}
			request := catalogTestRequest(http.MethodPost, test.target, strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			NewHandler(service, nil).ValidateCart(response, request)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestCartValidationHandlerDoesNotLeakServiceFailures(t *testing.T) {
	service := &cartValidationHTTPDouble{catalogHTTPServiceDouble: &catalogHTTPServiceDouble{}, err: errors.New("SECRET SQL")}
	request := catalogTestRequest(http.MethodPost, "/catalog/cart/validate", strings.NewReader(`{"items":[{"product_id":"1","quantity":"1"}]}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	NewHandler(service, nil).ValidateCart(response, request)
	if response.Code != 500 || strings.Contains(response.Body.String(), "SECRET SQL") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
