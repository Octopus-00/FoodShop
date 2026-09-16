package config

import (
	"os"
	"testing"
)

func TestLoadStorageRootAndExistingFields(t *testing.T) {
	values := map[string]string{"DB_HOST": "host", "DB_PORT": "5432", "DB_USER": "user", "DB_PASSWORD": "pass", "DB_NAME": "foodshop", "DB_SSLMODE": "disable", "STORAGE_ROOT": "/srv/foodshop/storage"}
	for key, value := range values {
		t.Setenv(key, value)
	}
	got := Load()
	if got.DBHost != "host" || got.DBPort != "5432" || got.DBUser != "user" || got.DBPassword != "pass" || got.DBName != "foodshop" || got.DBSSLMode != "disable" || got.StorageRoot != "/srv/foodshop/storage" {
		t.Fatal("chargement Config modifié")
	}
	t.Setenv("STORAGE_ROOT", "")
	if got := Load(); got.StorageRoot != "" {
		t.Fatal("STORAGE_ROOT vide invente une valeur")
	}
}

func TestLoadDistinguishesAbsentAndExplicitDatabaseMaxConns(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		previous, present := os.LookupEnv("DB_MAX_CONNS")
		if err := os.Unsetenv("DB_MAX_CONNS"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if present {
				if err := os.Setenv("DB_MAX_CONNS", previous); err != nil {
					t.Error(err)
				}
			}
		})
		if got := Load().DBMaxConns; got != nil {
			t.Fatalf("DBMaxConns = %q, want absent", *got)
		}
	})

	for _, value := range []string{"", "10", "15", "20", "30", "0", "-1", "abc", " 15 ", "2147483648"} {
		t.Run("present_"+value, func(t *testing.T) {
			t.Setenv("DB_MAX_CONNS", value)
			got := Load().DBMaxConns
			if got == nil || *got != value {
				t.Fatalf("DBMaxConns = %v, want present value %q", got, value)
			}
		})
	}
}
