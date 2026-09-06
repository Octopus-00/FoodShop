package orders

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeCheckoutRequestContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		wantOK      bool
	}{
		{name: "absent"},
		{name: "text", contentType: "text/plain"},
		{name: "json", contentType: "application/json", wantOK: true},
		{name: "json_utf8", contentType: "application/json; charset=utf-8", wantOK: true},
		{name: "json_utf8_case", contentType: "application/json; charset=UTF-8", wantOK: true},
		{name: "other_charset", contentType: "application/json; charset=iso-8859-1"},
		{name: "extra_parameter", contentType: "application/json; charset=utf-8; version=1"},
		{name: "broken", contentType: `application/json; charset="`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder, dto := decodeCheckoutForTest(t, test.contentType, `{}`)
			if test.wantOK {
				if recorder.Code != http.StatusOK || dto == nil {
					t.Fatalf("code = %d, dto = %#v", recorder.Code, dto)
				}
				return
			}
			assertCheckoutErrorResponse(t, recorder, http.StatusUnsupportedMediaType, "unsupported_media_type")
		})
	}
}

func TestDecodeCheckoutRequestStrictBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty"},
		{name: "null", body: `null`},
		{name: "array", body: `[]`},
		{name: "string", body: `"value"`},
		{name: "number", body: `42`},
		{name: "malformed", body: `{"items":`},
		{name: "unknown", body: `{"unknown":true}`},
		{name: "second_value", body: `{} {}`},
		{name: "numeric_quantity", body: `{"items":[{"product_id":"10","quantity":1.5}]}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder, dto := decodeCheckoutForTest(t, "application/json", test.body)
			if dto != nil {
				t.Fatalf("dto = %#v, want nil", dto)
			}
			assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
		})
	}
}

func TestDecodeCheckoutRequestBodyLimit(t *testing.T) {
	exact := `{}` + strings.Repeat(" ", maxCheckoutBody-2)
	recorder, dto := decodeCheckoutForTest(t, "application/json", exact)
	if recorder.Code != http.StatusOK || dto == nil {
		t.Fatalf("exact limit: code = %d, dto = %#v, body = %s", recorder.Code, dto, recorder.Body.String())
	}

	tooLarge := exact + " "
	recorder, dto = decodeCheckoutForTest(t, "application/json", tooLarge)
	if dto != nil {
		t.Fatalf("oversized dto = %#v", dto)
	}
	assertCheckoutErrorResponse(t, recorder, http.StatusRequestEntityTooLarge, "payload_too_large")
}

func TestDecodeCheckoutRequestAndConvertIDs(t *testing.T) {
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{name: "valid", body: `{"company_id":"50","items":[{"product_id":"10","quantity":"1.500"}]}`, ok: true},
		{name: "non_canonical_product", body: `{"items":[{"product_id":"010","quantity":"1"}]}`},
		{name: "overflow_product", body: `{"items":[{"product_id":"9223372036854775808","quantity":"1"}]}`},
		{name: "invalid_company", body: `{"company_id":"-1","items":[]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder, dto := decodeCheckoutForTest(t, "application/json", test.body)
			if dto == nil || recorder.Code != http.StatusOK {
				t.Fatalf("protocol decode failed: %s", recorder.Body.String())
			}
			request, err := checkoutRequestFromDTO(*dto, "exact-key")
			if test.ok {
				if err != nil || request.CompanyID == nil || *request.CompanyID != 50 || request.Items[0].ProductID != 10 || request.Items[0].Quantity != "1.500" {
					t.Fatalf("request = %#v, error = %v", request, err)
				}
			} else if err == nil {
				t.Fatalf("request = %#v, want parsing error", request)
			}
		})
	}
}

func TestReadCheckoutIdempotencyKey(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   string
		ok     bool
	}{
		{name: "absent"},
		{name: "one", values: []string{"key-1"}, want: "key-1", ok: true},
		{name: "empty", values: []string{""}, want: "", ok: true},
		{name: "spaces", values: []string{" key "}, want: " key ", ok: true},
		{name: "two", values: []string{"first", "second"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/orders/checkout", nil)
			for _, value := range test.values {
				request.Header.Add("idempotency-key", value)
			}
			got, err := readCheckoutIdempotencyKey(request)
			if test.ok {
				if err != nil || got != test.want {
					t.Fatalf("key = %q, error = %v", got, err)
				}
			} else if err != errInvalidCheckoutIdempotencyHeader {
				t.Fatalf("error = %v, want errInvalidCheckoutIdempotencyHeader", err)
			}
		})
	}
}

func decodeCheckoutForTest(t *testing.T, contentType, body string) (*httptest.ResponseRecorder, *checkoutRequestDTO) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/orders/checkout", strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	recorder := httptest.NewRecorder()
	var dto checkoutRequestDTO
	if !decodeCheckoutRequest(recorder, request, &dto) {
		return recorder, nil
	}
	return recorder, &dto
}

func TestDecodeCheckoutRequestReadFailure(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/orders/checkout", nil)
	request.Header.Set("Content-Type", "application/json")
	request.Body = io.NopCloser(failingCheckoutReader{})
	recorder := httptest.NewRecorder()
	var dto checkoutRequestDTO
	if decodeCheckoutRequest(recorder, request, &dto) {
		t.Fatal("decode succeeded with a failing reader")
	}
	assertCheckoutErrorResponse(t, recorder, http.StatusBadRequest, "invalid_request")
}

type failingCheckoutReader struct{}

func (failingCheckoutReader) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}
