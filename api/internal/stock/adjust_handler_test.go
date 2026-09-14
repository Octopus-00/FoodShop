package stock

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeAdjustmentRequestStrictly(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/admin/stock/7/adjust", strings.NewReader(`{"quantity":"2.500","expected_quantity":null,"movement_type":"LOSS"}`))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	decoded, ok := decodeAdjustmentRequest(w, request)
	if !ok || decoded.Quantity != "2.500" || decoded.ExpectedQuantity != nil || decoded.MovementType != MovementLoss {
		t.Fatalf("decoded=%+v status=%d", decoded, w.Code)
	}

	for _, body := range []string{
		`{"quantity":"1","expected_quantity":null}`,
		`{"quantity":"1","expected_quantity":null,"movement_type":"LOSS","unknown":true}`,
		`{"quantity":"1","quantity":"2","expected_quantity":null,"movement_type":"LOSS"}`,
		`{"quantity":1,"expected_quantity":null,"movement_type":"LOSS"}`,
		`[]`,
		`{"quantity":"1","expected_quantity":null,"movement_type":"LOSS"} {}`,
	} {
		request := httptest.NewRequest(http.MethodPost, "/admin/stock/7/adjust", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if _, ok := decodeAdjustmentRequest(w, request); ok || w.Code != http.StatusBadRequest {
			t.Fatalf("body=%s status=%d ok=%v", body, w.Code, ok)
		}
	}
}

func TestParseAdjustmentProductID(t *testing.T) {
	if id, ok := parseProductID("9223372036854775807"); !ok || id != 9223372036854775807 {
		t.Fatalf("id=%d ok=%v", id, ok)
	}
	for _, value := range []string{"", "0", "01", "-1", "+1", "1.0", "9223372036854775808"} {
		if _, ok := parseProductID(value); ok {
			t.Fatalf("accepted %q", value)
		}
	}
}
