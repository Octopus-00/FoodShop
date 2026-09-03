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
