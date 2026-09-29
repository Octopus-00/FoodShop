package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/users"
)

func productionEnvironment(string) string { return "production" }

func TestLoadRuntimeEnvironmentAcceptsMissingDotEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := loadRuntimeEnvironment(); err != nil {
		t.Fatalf("missing .env: %v", err)
	}
}

func TestParseCommand(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"unknown"},
		{"create"},
		{"create", "--email", "a@example.com", "--first-name", "A"},
		{"create", "--email", "a@example.com", "--first-name", "A", "--last-name", "B", "extra"},
		{"create", "--email", "a@example.com", "--first-name", "A", "--last-name", "B", "--password", "secret"},
		{"recover", "--admin-id", "0", "--expected-email", "a@example.com"},
		{"recover", "--admin-id", "1"},
	} {
		if _, err := parseCommand(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	create, err := parseCommand([]string{"create", "--email", "a@example.com", "--first-name", "A", "--last-name", "B"})
	if err != nil || create.mode != "create" || create.email != "a@example.com" {
		t.Fatalf("create=%+v err=%v", create, err)
	}
	recover, err := parseCommand([]string{"recover", "--admin-id", "7", "--expected-email", "old@example.com", "--new-email", "new@example.com"})
	if err != nil || recover.adminID != 7 || recover.newEmail != "new@example.com" {
		t.Fatalf("recover=%+v err=%v", recover, err)
	}
}

func TestRunRequiresProductionBeforeExecution(t *testing.T) {
	called := false
	code := run([]string{"recover", "--admin-id", "7", "--expected-email", "a@example.com"}, func(string) string { return "development" }, &bytes.Buffer{}, &bytes.Buffer{}, func(context.Context, command) (users.BootstrapAdminResult, error) {
		called = true
		return users.BootstrapAdminResult{}, nil
	})
	if code != exitUsage || called {
		t.Fatalf("code=%d called=%t", code, called)
	}
}

func TestRunExitCodesAndSafeOutput(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
	}{
		{"success", nil, exitSuccess},
		{"configuration", errBootstrapConfiguration, exitUsage},
		{"invalid", users.ErrBootstrapInvalidInput, exitUsage},
		{"refused", users.ErrBootstrapRefused, exitRefused},
		{"duplicate", users.ErrEmailAlreadyExists, exitRefused},
		{"database", errors.New("postgres://db-user:db-password@private/database?token=raw-secret"), exitDatabase},
		{"delivery", users.ErrBootstrapDelivery, exitDelivery},
		{"compensation", users.ErrBootstrapCompensation, exitDelivery},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run([]string{"create", "--email", "admin@example.com", "--first-name", "A", "--last-name", "B"}, productionEnvironment, &stdout, &stderr, func(context.Context, command) (users.BootstrapAdminResult, error) {
				return users.BootstrapAdminResult{ID: 9, Email: "admin@example.com", Created: true}, test.err
			})
			combined := stdout.String() + stderr.String()
			if code != test.code || strings.Contains(combined, "raw-secret") || strings.Contains(combined, "db-password") || strings.Contains(combined, "postgres://") {
				t.Fatalf("code=%d output=%q", code, combined)
			}
		})
	}
}
