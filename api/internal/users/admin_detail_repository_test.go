package users

import (
	"strings"
	"testing"
)

func TestAdminUserUpdateSQLIsScopedAndMonotonic(t *testing.T) {
	sql := strings.ToLower(updateAdminUserSQL)
	for _, required := range []string{
		"update users set", "where id=$1 and updated_at=$11",
		"greatest(now(),updated_at+interval '1 microsecond')",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("missing update guarantee %q", required)
		}
	}
	for _, forbidden := range []string{"password_hash", " role=", "customer_type=", "active=", "companies", "company_employee_permissions", "sessions", "orders", "invoices"} {
		if strings.Contains(sql, forbidden) {
			t.Fatalf("admin user update touches forbidden state %q", forbidden)
		}
	}
}
