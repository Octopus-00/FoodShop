package users

import (
	"strings"
	"testing"
)

func TestAdminUserUpdateSQLIsScopedAndMonotonic(t *testing.T) {
	sql := strings.ToLower(updateAdminUserSQL)
	for _, required := range []string{
		"update users set", "where id=$1 and updated_at=$11",
		"greatest(now(),updated_at+interval '1 microsecond')", "returning updated_at",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("missing update guarantee %q", required)
		}
	}
	mutation := strings.Split(sql, "\nreturning *")[0]
	for _, forbidden := range []string{"password_hash", " role=", "customer_type=", "active=", "companies", "company_employee_permissions", "sessions", "orders", "invoices"} {
		if strings.Contains(mutation, forbidden) {
			t.Fatalf("admin user update touches forbidden state %q", forbidden)
		}
	}
}

func TestAdminUserInvitationProjectionAndTokenRevocationAreEmailBound(t *testing.T) {
	projection := strings.ToLower(adminUserDetailColumns)
	for _, required := range []string{
		"t.email_at_issue=u.email",
		"t.consumed_at is null",
		"t.revoked_at is null",
		"t.expires_at>clock_timestamp()",
	} {
		if !strings.Contains(projection, required) {
			t.Fatalf("missing invitation projection guarantee %q", required)
		}
	}
	revocation := strings.ToLower(revokeOpenPasswordTokensSQL)
	for _, required := range []string{
		"update user_password_tokens set revoked_at=$2",
		"where user_id=$1",
		"consumed_at is null",
		"revoked_at is null",
	} {
		if !strings.Contains(revocation, required) {
			t.Fatalf("missing password token revocation guarantee %q", required)
		}
	}
	for _, forbidden := range []string{"purpose='invitation'", "purpose='reset'", "expires_at>"} {
		if strings.Contains(revocation, forbidden) {
			t.Fatalf("password token revocation is incorrectly narrowed by %q", forbidden)
		}
	}
}
