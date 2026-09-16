package config

import (
	"os"
	"testing"
)

func TestCookieSecure(t *testing.T) {
	// Restaurer l'environnement après le test, y compris son absence initiale.
	old, present := os.LookupEnv("COOKIE_SECURE")
	t.Cleanup(func() {
		if present {
			os.Setenv("COOKIE_SECURE", old)
		} else {
			os.Unsetenv("COOKIE_SECURE")
		}
	})
	os.Unsetenv("COOKIE_SECURE")
	t.Setenv("FOODSHOP_ENV", "development")
	if got, err := LoadCookieSecure(); err != nil || !got {
		t.Fatal("défaut non sécurisé")
	}
	for _, value := range []string{"true", "false", "", "TRUE", "0", " false "} {
		os.Setenv("COOKIE_SECURE", value)
		got, err := LoadCookieSecure()
		valid := value == "true" || value == "false"
		if (err == nil) != valid || (valid && got != (value == "true")) {
			t.Fatalf("parsing incorrect pour %q", value)
		}
	}
}

func TestCookieSecureProductionInvariant(t *testing.T) {
	t.Setenv("FOODSHOP_ENV", "production")
	t.Setenv("COOKIE_SECURE", "true")
	if secure, err := LoadCookieSecure(); err != nil || !secure {
		t.Fatalf("secure=%t err=%v", secure, err)
	}
	t.Setenv("COOKIE_SECURE", "false")
	if _, err := LoadCookieSecure(); err == nil || err.Error() != "COOKIE_SECURE doit valoir true en production" {
		t.Fatalf("err=%v", err)
	}
}

func TestCookieSecureDevelopmentAllowsLocalHTTP(t *testing.T) {
	t.Setenv("FOODSHOP_ENV", "development")
	t.Setenv("COOKIE_SECURE", "false")
	if secure, err := LoadCookieSecure(); err != nil || secure {
		t.Fatalf("secure=%t err=%v", secure, err)
	}
}
