package catalog

import (
	"strings"
	"testing"
)

func TestImageRevisionIsDeterministicOpaqueAndChangesWithPath(t *testing.T) {
	firstPath := "products/42/0123456789abcdef0123456789abcdef.png"
	secondPath := "products/42/fedcba9876543210fedcba9876543210.jpg"
	first := imageRevision(&firstPath)
	repeated := imageRevision(&firstPath)
	second := imageRevision(&secondPath)
	if first == nil || repeated == nil || second == nil || *first != *repeated || *first == *second {
		t.Fatalf("revisions first=%v repeated=%v second=%v", first, repeated, second)
	}
	if len(*first) != 16 || !validImageRevision(*first) {
		t.Fatalf("revision=%q is not canonical 96-bit Base64URL", *first)
	}
	for _, fragment := range []string{"products", "42", "01234567", ".png", "/"} {
		if strings.Contains(*first, fragment) {
			t.Fatalf("revision %q exposes path fragment %q", *first, fragment)
		}
	}
	if imageRevision(nil) != nil {
		t.Fatal("nil image path produced a revision")
	}
}

func TestValidImageRevisionRejectsNonCanonicalValues(t *testing.T) {
	for _, value := range []string{"", "short", "AAAAAAAAAAAAAAAA=", "AAAAAAAAAAAAAAA+", "AAAAAAAAAAAAAAA/", "AAAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAA\n"} {
		if validImageRevision(value) {
			t.Fatalf("invalid revision accepted: %q", value)
		}
	}
}
