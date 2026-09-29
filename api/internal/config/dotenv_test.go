package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dotEnvTestKey = "FOODSHOP_DOTENV_OPTIONAL_TEST"

func TestLoadDotEnvOptionalLoadsPresentFile(t *testing.T) {
	directory := t.TempDir()
	writeDotEnv(t, directory, dotEnvTestKey+"=from-file\n")
	withoutEnvironment(t, dotEnvTestKey)

	if err := LoadDotEnvOptional(filepath.Join(directory, ".env")); err != nil {
		t.Fatalf("load present .env: %v", err)
	}
	if value := os.Getenv(dotEnvTestKey); value != "from-file" {
		t.Fatalf("value=%q", value)
	}
}

func TestLoadDotEnvOptionalAcceptsAbsentFileAndProcessEnvironment(t *testing.T) {
	t.Setenv(dotEnvTestKey, "from-process")
	if err := LoadDotEnvOptional(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatalf("absent .env: %v", err)
	}
	if value := os.Getenv(dotEnvTestKey); value != "from-process" {
		t.Fatalf("value=%q", value)
	}
}

func TestLoadDotEnvOptionalKeepsProcessEnvironmentPriority(t *testing.T) {
	directory := t.TempDir()
	writeDotEnv(t, directory, dotEnvTestKey+"=from-file\n")
	t.Setenv(dotEnvTestKey, "from-process")

	if err := LoadDotEnvOptional(filepath.Join(directory, ".env")); err != nil {
		t.Fatalf("load .env: %v", err)
	}
	if value := os.Getenv(dotEnvTestKey); value != "from-process" {
		t.Fatalf("value=%q", value)
	}
}

func TestLoadDotEnvOptionalRejectsReadAndSyntaxErrorsWithoutLeakingContent(t *testing.T) {
	directory := t.TempDir()
	if err := LoadDotEnvOptional(directory); err == nil {
		t.Fatal("directory accepted as .env")
	}

	path := filepath.Join(t.TempDir(), ".env")
	const secret = "do-not-log-this-secret"
	const secretKey = "FOODSHOP_DOTENV_SECRET_TEST"
	withoutEnvironment(t, secretKey)
	writeDotEnv(t, filepath.Dir(path), secretKey+"="+secret+"\nINVALID LINE\n")
	err := LoadDotEnvOptional(path)
	if err == nil {
		t.Fatal("invalid .env accepted")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), secretKey) {
		t.Fatalf("error exposes .env content: %q", err)
	}
}

func writeDotEnv(t *testing.T, directory, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(directory, ".env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func withoutEnvironment(t *testing.T, name string) {
	t.Helper()
	value, present := os.LookupEnv(name)
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if present {
			_ = os.Setenv(name, value)
			return
		}
		_ = os.Unsetenv(name)
	})
}
