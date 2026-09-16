package clientip

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestResolverRemoteAddresses(t *testing.T) {
	resolver := NewResolver(nil)
	for _, test := range []struct {
		name, remote, expected string
	}{
		{"IPv4", "192.0.2.4:1234", "192.0.2.4"},
		{"IPv6", "[2001:db8::4]:1234", "2001:db8::4"},
		{"IPv4-mapped IPv6", "[::ffff:192.0.2.4]:1234", "192.0.2.4"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/", nil)
			request.RemoteAddr = test.remote
			if got := resolver.Key(request); got != test.expected {
				t.Fatalf("ClientIP = %q, want %q", got, test.expected)
			}
		})
	}
}

func TestResolverIgnoresHeadersFromUntrustedPeer(t *testing.T) {
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "192.0.2.10:1234"
	request.Header.Set("X-Real-IP", "198.51.100.1")
	request.Header.Set("X-Forwarded-For", "203.0.113.1")
	request.Header.Set("Forwarded", "for=203.0.113.2")
	if got := NewResolver(nil).Key(request); got != "192.0.2.10" {
		t.Fatal(got)
	}
}

func TestResolverTrustsOnlyOneCanonicalRealIP(t *testing.T) {
	resolver := NewResolver([]netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("2001:db8:1::/48"),
	})
	for _, test := range []struct {
		name, remote string
		headers      []string
		expected     string
	}{
		{"trusted IPv4", "127.0.0.1:1234", []string{"198.51.100.8"}, "198.51.100.8"},
		{"trusted IPv6 CIDR", "[2001:db8:1::8]:1234", []string{"2001:db8:2::9"}, "2001:db8:2::9"},
		{"missing", "127.0.0.1:1234", nil, "127.0.0.1"},
		{"invalid", "127.0.0.1:1234", []string{"not-an-ip"}, "127.0.0.1"},
		{"comma list", "127.0.0.1:1234", []string{"198.51.100.1, 203.0.113.1"}, "127.0.0.1"},
		{"multiple fields", "127.0.0.1:1234", []string{"198.51.100.1", "203.0.113.1"}, "127.0.0.1"},
		{"mapped client", "127.0.0.1:1234", []string{"::ffff:198.51.100.8"}, "198.51.100.8"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/", nil)
			request.RemoteAddr = test.remote
			for _, value := range test.headers {
				request.Header.Add("X-Real-IP", value)
			}
			if got := resolver.Key(request); got != test.expected {
				t.Fatalf("ClientIP = %q, want %q", got, test.expected)
			}
		})
	}
}
