package packaging

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type ledgerStub struct{ createCalls int }

func (stub *ledgerStub) Balance(context.Context, int64) ([]BalanceItem, error) {
	return []BalanceItem{}, nil
}
func (stub *ledgerStub) History(context.Context, int64) ([]Movement, error) { return []Movement{}, nil }
func (stub *ledgerStub) Create(context.Context, int64, int64, CreateMovementInput) (CreateMovementResult, error) {
	stub.createCalls++
	return CreateMovementResult{}, nil
}

func TestCreateMovementRejectsStrictJSONFailuresBeforeService(t *testing.T) {
	valid := `{"packaging_type_id":"1","movement_type":"RETURN","quantity":5,"occurred_at":"2026-09-10T10:00:00Z","reason":"Retour"}`
	tests := []struct {
		name, body, media string
		status            int
	}{
		{"unknown", strings.Replace(valid, `"reason":"Retour"`, `"reason":"Retour","order_id":"9"`, 1), "application/json", 400},
		{"duplicate", strings.Replace(valid, `"quantity":5`, `"quantity":5,"quantity":6`, 1), "application/json", 400},
		{"multiple", valid + `{}`, "application/json", 400},
		{"wrong type", strings.Replace(valid, `"quantity":5`, `"quantity":"5"`, 1), "application/json", 400},
		{"null", strings.Replace(valid, `"quantity":5`, `"quantity":null`, 1), "application/json", 400},
		{"media", valid, "text/plain", 415},
		{"oversized", valid + strings.Repeat(" ", maxManualMovementBody), "application/json", 413},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := &ledgerStub{}
			handler := NewHandler(nil).WithLedger(stub)
			request := httptest.NewRequest(http.MethodPost, "/admin/companies/2/packaging-movements", strings.NewReader(test.body))
			request.SetPathValue("companyId", "2")
			request.Header.Set("Content-Type", test.media)
			response := httptest.NewRecorder()
			handler.CreateMovement(response, request)
			if response.Code != test.status || stub.createCalls != 0 {
				t.Fatalf("status/calls=%d/%d body=%s", response.Code, stub.createCalls, response.Body.String())
			}
		})
	}
}

func TestLedgerReadDTOsPreserveExactIntegerStrings(t *testing.T) {
	stub := ledgerProjectionStub{}
	handler := NewHandler(nil).WithLedger(stub)
	for _, endpoint := range []struct {
		path string
		call func(http.ResponseWriter, *http.Request)
		want string
	}{
		{"/admin/companies/2/packaging-balance", handler.Balance, `"balance":"9007199254740993"`},
		{"/admin/companies/2/packaging-movements", handler.Movements, `"quantity_delta":"-9007199254740993"`},
	} {
		request := httptest.NewRequest(http.MethodGet, endpoint.path, nil)
		request.SetPathValue("companyId", "2")
		response := httptest.NewRecorder()
		endpoint.call(response, request)
		if response.Code != 200 || !strings.Contains(response.Body.String(), endpoint.want) {
			t.Fatalf("response=%d %s", response.Code, response.Body.String())
		}
	}
}

type ledgerProjectionStub struct{}

func (ledgerProjectionStub) Balance(context.Context, int64) ([]BalanceItem, error) {
	return []BalanceItem{{PackagingTypeID: 9223372036854775807, Name: "Palox", Active: true, Balance: "9007199254740993"}}, nil
}
func (ledgerProjectionStub) History(context.Context, int64) ([]Movement, error) {
	return []Movement{{ID: 9223372036854775807, PackagingTypeID: 1, MovementType: MovementReturn, QuantityDelta: "-9007199254740993", CreatedByUserID: 9}}, nil
}
func (ledgerProjectionStub) Create(context.Context, int64, int64, CreateMovementInput) (CreateMovementResult, error) {
	return CreateMovementResult{}, nil
}
