package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/testdb"
	"foodshop/api/internal/users"

	"github.com/joho/godotenv"
)

func TestLoginCanonicalEmailPostgreSQL(t *testing.T) {
	if os.Getenv("FOODSHOP_RUN_DB_TESTS") != "1" {
		t.Skip("set FOODSHOP_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	if err := godotenv.Load("../../.env"); err != nil && !os.IsNotExist(err) {
		t.Fatal("load test environment")
	}
	temporaryDB := testdb.Create(t, "auth", "../../migrations")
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

	const email = "login-case-fixture@example.invalid"
	const password = "fictitious canonical login password"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal("hash fixture password")
	}
	if _, err := tx.Exec(context.Background(), `INSERT INTO users
        (email,password_hash,first_name,last_name,customer_type,role)
        VALUES($1,$2,'Login','Fixture','INDIVIDUAL','USER')`, email, hash); err != nil {
		t.Fatal("insert login fixture")
	}
	service, err := NewService(users.NewRepository(tx), VerifyPassword)
	if err != nil {
		t.Fatal("create auth service")
	}
	sessionManager := canonicalLoginSessionManager{}
	for _, supplied := range []string{email, "LOGIN-CASE-FIXTURE@EXAMPLE.INVALID"} {
		body, _ := json.Marshal(map[string]string{"email": supplied, "password": password})
		request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		NewHandler(service, sessionManager, CookieConfig{LocalHTTP: true}).Login(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("login refused for canonical-equivalent email: %d", response.Code)
		}
		var result struct {
			User struct {
				Email string `json:"email"`
			} `json:"user"`
		}
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil || result.User.Email != email {
			t.Fatal("login did not return canonical email")
		}
	}
}

type canonicalLoginSessionManager struct{}

func (canonicalLoginSessionManager) Create(context.Context, int64) (sessions.CreatedSession, error) {
	return sessions.CreatedSession{Token: "fictitious-session", CSRFToken: "fictitious-csrf"}, nil
}

func (canonicalLoginSessionManager) RevokeWithCSRF(context.Context, string, string) error {
	return nil
}
