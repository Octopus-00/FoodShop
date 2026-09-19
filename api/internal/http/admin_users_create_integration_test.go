package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/mailer"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/testdb"
	"foodshop/api/internal/users"

	"github.com/joho/godotenv"
)

type adminCreateIntegrationValidator struct{ userID int64 }
type adminCreateMailStub struct{}

func (adminCreateMailStub) SendPasswordInvitation(context.Context, mailer.PasswordLinkMail) error {
	return nil
}
func (adminCreateMailStub) SendPasswordReset(context.Context, mailer.PasswordLinkMail) error {
	return nil
}

func (v adminCreateIntegrationValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return sessions.Identity{UserID: v.userID, Role: users.RoleAdmin, CustomerType: users.CustomerIndividual}, nil
}

func (v adminCreateIntegrationValidator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return sessions.Identity{UserID: v.userID, Role: users.RoleAdmin, CustomerType: users.CustomerIndividual}, nil
}

func TestAdminUserCreateHTTPPostgreSQLConcurrencyAndList(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	temporaryDB := testdb.Create(t, "http", "../../migrations")
	testConfig := config.Load()
	testConfig.DBName = temporaryDB.Name
	pool, err := database.ConnectPool(context.Background(), testConfig)
	if err != nil {
		t.Fatal("connect test database")
	}
	defer pool.Close()

	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal("begin fixture transaction")
	}
	defer tx.Rollback(context.Background())
	var adminID int64
	if err = tx.QueryRow(context.Background(), `INSERT INTO users(email,password_hash,first_name,last_name,role,customer_type,active) VALUES('admin-create-http-fixture@example.invalid','fixture-not-a-password','Admin','Fixture','ADMIN','INDIVIDUAL',TRUE) RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal("create active admin fixture")
	}
	marker := fmt.Sprintf("admin-http-%d", time.Now().UnixNano())

	repository := users.NewRepository(tx)
	tokenService := passwordtokens.NewService(passwordtokens.NewPostgreSQLStore(tx), auth.HashPassword)
	service := users.NewAdminCreateService(repository, auth.HashPassword).WithInvitation(passwordtokens.GenerateSecret, adminCreateMailStub{}, "http://localhost:4200", tokenService.RevokeIssued)
	handler := users.NewAdminHandler(repository).WithCreate(service, adminUsersIdentityReader)
	cfg := auth.CookieConfig{LocalHTTP: true}
	validator := adminCreateIntegrationValidator{userID: adminID}
	router := NewRouter(auth.NewHandler(nil, nil, cfg), catalog.NewHandler(nil, nil), categories.NewHandler(nil), subcategories.NewHandler(nil), products.NewHandler(nil), promotions.NewHandler(nil), orders.NewHandler(nil), auth.RequireAuthentication(validator, cfg), auth.RequireMutationAuthentication(validator, cfg), ApplicationHandlers{Users: handler})

	email := marker + "-email@example.invalid"
	statuses := concurrentAdminCreateRequests(router, []string{
		adminCreateIntegrationBody(email, ""),
		adminCreateIntegrationBody(strings.ToUpper(email), ""),
	})
	if statuses[0] != http.StatusCreated || statuses[1] != http.StatusConflict {
		t.Fatalf("email concurrency statuses=%v", statuses)
	}
	var emailRows int
	if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email=$1`, email).Scan(&emailRows); err != nil || emailRows != 1 {
		t.Fatal("email concurrency row count")
	}

	customerNumber := marker + "-customer"
	statuses = concurrentAdminCreateRequests(router, []string{
		adminCreateIntegrationBody(marker+"-customer-a@example.invalid", customerNumber),
		adminCreateIntegrationBody(marker+"-customer-b@example.invalid", customerNumber),
	})
	if statuses[0] != http.StatusCreated || statuses[1] != http.StatusConflict {
		t.Fatalf("customer number concurrency statuses=%v", statuses)
	}
	var customerRows int
	if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE customer_number=$1`, customerNumber).Scan(&customerRows); err != nil || customerRows != 1 {
		t.Fatal("customer number concurrency row count")
	}

	request := httptest.NewRequest(http.MethodGet, "/admin/users?q="+marker, nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), email) {
		t.Fatal("created user missing from admin list")
	}

	var unset, activeTokens, events int
	if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email LIKE $1 AND password_hash IS NULL`, marker+"-%@example.invalid").Scan(&unset); err != nil || unset != 2 {
		t.Fatal("created accounts must await password setup")
	}
	if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM user_password_tokens t JOIN users u ON u.id=t.user_id WHERE u.email LIKE $1 AND t.purpose='INVITATION' AND t.revoked_at IS NULL`, marker+"-%@example.invalid").Scan(&activeTokens); err != nil || activeTokens != 2 {
		t.Fatal("active invitations missing")
	}
	if err := tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM security_events e JOIN users u ON u.id=e.target_user_id WHERE u.email LIKE $1`, marker+"-%@example.invalid").Scan(&events); err != nil || events != 4 {
		t.Fatal("security events missing")
	}
}

func concurrentAdminCreateRequests(router http.Handler, bodies []string) []int {
	statuses := make([]int, len(bodies))
	for index, body := range bodies {
		request := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-CSRF-Token", "VALID_CSRF")
		request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		statuses[index] = response.Code
	}
	sort.Ints(statuses)
	return statuses
}

func adminCreateIntegrationBody(email, customerNumber string) string {
	customer := "null"
	if customerNumber != "" {
		customer = fmt.Sprintf("%q", customerNumber)
	}
	return fmt.Sprintf(`{"role":"ADMIN","customer_type":"INDIVIDUAL","customer_number":%s,"email":%q,"first_name":"HTTP","last_name":"Fixture","phone":null,"address":null,"postal_code":null,"locality":null,"country":null}`, customer, email)
}
