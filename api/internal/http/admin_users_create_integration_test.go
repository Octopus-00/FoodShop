package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/users"

	"github.com/joho/godotenv"
)

type adminCreateIntegrationValidator struct{}

func (adminCreateIntegrationValidator) Validate(context.Context, string) (sessions.Identity, error) {
	return sessions.Identity{UserID: 1, Role: users.RoleAdmin, CustomerType: users.CustomerIndividual}, nil
}

func (adminCreateIntegrationValidator) ValidateWithCSRF(_ context.Context, _ string, csrf string) (sessions.Identity, error) {
	if csrf != "VALID_CSRF" {
		return sessions.Identity{}, sessions.ErrInvalidCSRFToken
	}
	return sessions.Identity{UserID: 1, Role: users.RoleAdmin, CustomerType: users.CustomerIndividual}, nil
}

func TestAdminUserCreateHTTPPostgreSQLConcurrencyAndList(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	pool, err := database.ConnectPool(context.Background(), config.Load())
	if err != nil {
		t.Fatal("connect test database")
	}
	defer pool.Close()

	marker := fmt.Sprintf("admin-http-%d", time.Now().UnixNano())
	pattern := marker + "-%@example.invalid"
	cleanup := func() {
		if _, cleanupErr := pool.Exec(context.Background(), `DELETE FROM users WHERE email LIKE $1`, pattern); cleanupErr != nil {
			t.Fatal("cleanup HTTP admin user fixtures")
		}
	}
	defer cleanup()

	repository := users.NewRepository(pool)
	service := users.NewAdminCreateService(repository, auth.HashPassword)
	handler := users.NewAdminHandler(repository).WithCreate(service, adminUsersIdentityReader)
	cfg := auth.CookieConfig{LocalHTTP: true}
	validator := adminCreateIntegrationValidator{}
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
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email=$1`, email).Scan(&emailRows); err != nil || emailRows != 1 {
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
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE customer_number=$1`, customerNumber).Scan(&customerRows); err != nil || customerRows != 1 {
		t.Fatal("customer number concurrency row count")
	}

	request := httptest.NewRequest(http.MethodGet, "/admin/users?q="+marker, nil)
	request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), email) {
		t.Fatal("created user missing from admin list")
	}

	cleanup()
	var remaining int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email LIKE $1`, pattern).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("HTTP admin user fixtures remain")
	}
}

func concurrentAdminCreateRequests(router http.Handler, bodies []string) []int {
	statuses := make([]int, len(bodies))
	var wait sync.WaitGroup
	wait.Add(len(bodies))
	for index, body := range bodies {
		go func() {
			defer wait.Done()
			request := httptest.NewRequest(http.MethodPost, "/admin/users", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-CSRF-Token", "VALID_CSRF")
			request.AddCookie(&http.Cookie{Name: "foodshop_session", Value: "SESSION"})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			statuses[index] = response.Code
		}()
	}
	wait.Wait()
	sort.Ints(statuses)
	return statuses
}

func adminCreateIntegrationBody(email, customerNumber string) string {
	customer := "null"
	if customerNumber != "" {
		customer = fmt.Sprintf("%q", customerNumber)
	}
	return fmt.Sprintf(`{"role":"ADMIN","customer_type":"INDIVIDUAL","customer_number":%s,"email":%q,"password":"fictitious initial password","first_name":"HTTP","last_name":"Fixture","phone":null,"address":null,"postal_code":null,"locality":null,"country":null}`, customer, email)
}
