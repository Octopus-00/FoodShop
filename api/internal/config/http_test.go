package config

import "testing"

func TestLoadTrustedProxyCIDRs(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	if prefixes, err := LoadTrustedProxyCIDRs(); err != nil || len(prefixes) != 0 {
		t.Fatalf("prefixes=%v err=%v", prefixes, err)
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.0/8,::1/128")
	prefixes, err := LoadTrustedProxyCIDRs()
	if err != nil || len(prefixes) != 2 || prefixes[0].String() != "127.0.0.0/8" || prefixes[1].String() != "::1/128" {
		t.Fatalf("prefixes=%v err=%v", prefixes, err)
	}
	for _, invalid := range []string{"invalid", "127.0.0.1", "127.0.0.0/8,", "127.0.0.0/8, ::1/128"} {
		t.Setenv("TRUSTED_PROXY_CIDRS", invalid)
		if _, err := LoadTrustedProxyCIDRs(); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
}

func TestLoadHTTPAddress(t *testing.T) {
	t.Setenv("FOODSHOP_ENV", "development")
	t.Setenv("HTTP_ADDR", "")
	if got, err := LoadHTTPAddress(); err != nil || got != ":8080" {
		t.Fatalf("address=%q err=%v", got, err)
	}
	t.Setenv("HTTP_ADDR", "0.0.0.0:9090")
	if got, err := LoadHTTPAddress(); err != nil || got != "0.0.0.0:9090" {
		t.Fatalf("address=%q err=%v", got, err)
	}

	t.Setenv("FOODSHOP_ENV", "production")
	t.Setenv("HTTP_ADDR", "")
	if got, err := LoadHTTPAddress(); err != nil || got != "127.0.0.1:8080" {
		t.Fatalf("address=%q err=%v", got, err)
	}
	for _, address := range []string{"127.0.0.1:8080", "[::1]:8080"} {
		t.Setenv("HTTP_ADDR", address)
		if got, err := LoadHTTPAddress(); err != nil || got != address {
			t.Fatalf("address=%q got=%q err=%v", address, got, err)
		}
	}
	for _, address := range []string{":8080", "0.0.0.0:8080", "[::]:8080", "192.0.2.1:8080", "localhost:8080", "127.0.0.1:0"} {
		t.Setenv("HTTP_ADDR", address)
		if _, err := LoadHTTPAddress(); err == nil {
			t.Fatalf("production accepted %q", address)
		}
	}
}
