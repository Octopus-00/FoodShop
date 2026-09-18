package users

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type adminReaderStub struct {
	input  AdminListInput
	result AdminListResult
	err    error
}

func (s *adminReaderStub) ListAdmin(_ context.Context, x AdminListInput) (AdminListResult, error) {
	s.input = x
	return s.result, s.err
}
func TestAdminUsersListExactAndSafeDTO(t *testing.T) {
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.FixedZone("x", 3600))
	reader := &adminReaderStub{result: AdminListResult{Total: 9223372036854775807, Items: []AdminUser{{ID: 9223372036854775807, Email: "admin@example.invalid", FirstName: "Ada", LastName: "Min", Role: "ADMIN", CustomerType: "INDIVIDUAL", Active: true, Company: &AdminCompany{ID: 9223372036854775806, Name: "Example"}, CreatedAt: now, UpdatedAt: now}}}}
	w := httptest.NewRecorder()
	NewAdminHandler(reader).List(w, httptest.NewRequest("GET", "/admin/users?page=2&limit=40&role=ADMIN&customer_type=INDIVIDUAL&active=true&q=Ada", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("response")
	}
	var body map[string]any
	if json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatal("json")
	}
	text := w.Body.String()
	for _, forbidden := range []string{"password_hash", "password", "token", "session", "csrf", "secret"} {
		if strings.Contains(strings.ToLower(text), forbidden) {
			t.Fatalf("sensitive key %s", forbidden)
		}
	}
	if body["total"] != "9223372036854775807" || reader.input.Page != 2 || reader.input.Active == nil || !*reader.input.Active {
		t.Fatal("mapping")
	}
}
func TestAdminUsersQueryStrict(t *testing.T) {
	for _, url := range []string{"/admin/users?unknown=1", "/admin/users?page=01", "/admin/users?page=1%20OR%201%3D1", "/admin/users?limit=1%3BSELECT", "/admin/users?role=OTHER", "/admin/users?role=UNION%20SELECT", "/admin/users?customer_type=OTHER", "/admin/users?customer_type=UNION%20SELECT", "/admin/users?active=yes", "/admin/users?limit=101", "/admin/users?q=" + strings.Repeat("x", 101), "/admin/users?role=USER&role=ADMIN"} {
		w := httptest.NewRecorder()
		NewAdminHandler(&adminReaderStub{}).List(w, httptest.NewRequest("GET", url, nil))
		if w.Code != 400 {
			t.Fatalf("accepted %s", url)
		}
	}
}
func TestAdminUsersTechnicalErrorIsPublic(t *testing.T) {
	w := httptest.NewRecorder()
	NewAdminHandler(&adminReaderStub{err: errors.New("SENSITIVE")}).List(w, httptest.NewRequest("GET", "/admin/users", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "SENSITIVE") {
		t.Fatal("technical leak")
	}
}
