package main

import (
	"strings"
	"testing"
)

func TestMigrationCheckFailuresAreOperationalAndSecretFree(t *testing.T) {
	for _, message := range []string{
		migrationCheckConfigFailure,
		migrationCheckConnectionFailure,
		migrationCheckMigrationFailure,
	} {
		for _, forbidden := range []string{"postgres://", "password", "token", "dsn", "smtp"} {
			if strings.Contains(strings.ToLower(message), forbidden) {
				t.Fatalf("message %q contains %q", message, forbidden)
			}
		}
	}
}

func TestLoadRuntimeEnvironmentAcceptsMissingDotEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := loadRuntimeEnvironment(); err != nil {
		t.Fatalf("missing .env: %v", err)
	}
}
