package config

import "testing"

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
