package companies

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type readerStub struct {
	input  ListInput
	result ListResult
	err    error
}

func (s *readerStub) List(_ context.Context, x ListInput) (ListResult, error) {
	s.input = x
	return s.result, s.err
}
func TestListDTOExactAndSafe(t *testing.T) {
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	r := &readerStub{result: ListResult{Total: 9223372036854775807, Items: []Company{{ID: 9223372036854775807, Name: "Co", Address: "Rue", PostalCode: "1", Locality: "Ville", Country: "CH", Active: true, MainAccount: MainAccount{ID: 9, Email: "a@example.invalid", FirstName: "A", LastName: "B", Active: false}, EmployeeCount: 9007199254740993, CreatedAt: now, UpdatedAt: now}}}}
	w := httptest.NewRecorder()
	NewHandler(r).List(w, httptest.NewRequest("GET", "/admin/companies?page=2&limit=40&active=true&q=Co", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("response")
	}
	var body map[string]any
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body["total"] != "9223372036854775807" {
		t.Fatal("total")
	}
	text := strings.ToLower(w.Body.String())
	for _, x := range []string{"password_hash", "password", "token", "session", "csrf", "secret"} {
		if strings.Contains(text, x) {
			t.Fatal("sensitive")
		}
	}
	if r.input.Active == nil || !*r.input.Active || r.input.Page != 2 {
		t.Fatal("query")
	}
}
func TestStrictQueryAndTechnicalError(t *testing.T) {
	for _, u := range []string{"/admin/companies?x=1", "/admin/companies?page=01", "/admin/companies?limit=101", "/admin/companies?active=yes", "/admin/companies?q=" + strings.Repeat("x", 101), "/admin/companies?q=a&q=b"} {
		w := httptest.NewRecorder()
		NewHandler(&readerStub{}).List(w, httptest.NewRequest("GET", u, nil))
		if w.Code != 400 {
			t.Fatalf("accepted %s", u)
		}
	}
	w := httptest.NewRecorder()
	NewHandler(&readerStub{err: errors.New("SENSITIVE")}).List(w, httptest.NewRequest("GET", "/admin/companies", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "SENSITIVE") {
		t.Fatal("leak")
	}
}
