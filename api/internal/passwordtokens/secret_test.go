package passwordtokens

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestGenerateAndHashSecret(t *testing.T) {
	raw, digest, err := GenerateSecret()
	if err != nil || len(digest) != 32 || len(raw) != 43 {
		t.Fatal("invalid generated secret")
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(decoded) != 32 {
		t.Fatal("secret is not canonical Base64URL")
	}
	recomputed, err := HashSecret(raw)
	if err != nil || !bytes.Equal(digest, recomputed) {
		t.Fatal("secret digest mismatch")
	}
	raw2, digest2, err := GenerateSecret()
	if err != nil || raw2 == raw || bytes.Equal(digest2, digest) {
		t.Fatal("secrets are not independent")
	}
}

func TestHashSecretRejectsMalformedValues(t *testing.T) {
	for _, raw := range []string{"", "!", base64.RawURLEncoding.EncodeToString(make([]byte, 31)), base64.URLEncoding.EncodeToString(make([]byte, 32))} {
		if _, err := HashSecret(raw); err != ErrInvalidToken {
			t.Fatal("malformed secret accepted")
		}
	}
}
