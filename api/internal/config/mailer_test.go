package config

import "testing"

func TestLoadMailerDevelopmentAndProductionSafety(t *testing.T) {
	t.Setenv("FOODSHOP_ENV", "development")
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1025")
	t.Setenv("SMTP_FROM_ADDRESS", "noreply@foodshop.local")
	t.Setenv("CONTACT_RECIPIENT_EMAIL", "contact@foodshop.local")
	t.Setenv("SMTP_STARTTLS", "false")
	t.Setenv("SMTP_AUTH", "false")
	t.Setenv("APP_PUBLIC_URL", "http://localhost:4200")
	if cfg, err := LoadMailer(); err != nil || cfg.Port != 1025 || cfg.StartTLS || cfg.Auth {
		t.Fatalf("dev mailer: %#v %v", cfg, err)
	}
	t.Setenv("FOODSHOP_ENV", "production")
	t.Setenv("SMTP_USERNAME", "user")
	t.Setenv("SMTP_PASSWORD", "secret")
	t.Setenv("SMTP_STARTTLS", "true")
	t.Setenv("SMTP_AUTH", "true")
	t.Setenv("APP_PUBLIC_URL", "https://foodshop.example")
	if _, err := LoadMailer(); err == nil {
		t.Fatal("loopback SMTP accepted in production")
	}
	t.Setenv("SMTP_HOST", "mail.infomaniak.com")
	if _, err := LoadMailer(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_PUBLIC_URL", "http://foodshop.example")
	if _, err := LoadMailer(); err == nil {
		t.Fatal("HTTP public URL accepted in production")
	}
}

func TestLoadMailerRequiresCanonicalContactRecipient(t *testing.T) {
	t.Setenv("FOODSHOP_ENV", "development")
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1025")
	t.Setenv("SMTP_FROM_ADDRESS", "noreply@foodshop.local")
	t.Setenv("SMTP_STARTTLS", "false")
	t.Setenv("SMTP_AUTH", "false")
	t.Setenv("APP_PUBLIC_URL", "http://localhost:4200")
	for _, value := range []string{"", "FoodShop <contact@foodshop.local>", " contact@foodshop.local"} {
		t.Setenv("CONTACT_RECIPIENT_EMAIL", value)
		if _, err := LoadMailer(); err == nil {
			t.Fatalf("invalid contact recipient accepted: %q", value)
		}
	}
}
