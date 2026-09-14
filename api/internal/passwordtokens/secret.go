package passwordtokens

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const secretBytes = 32

func GenerateSecret() (string, []byte, error) {
	secret := make([]byte, secretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(secret)
	digest := sha256.Sum256(secret)
	return raw, digest[:], nil
}

func HashSecret(raw string) ([]byte, error) {
	secret, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(secret) != secretBytes || base64.RawURLEncoding.EncodeToString(secret) != raw {
		return nil, ErrInvalidToken
	}
	digest := sha256.Sum256(secret)
	return digest[:], nil
}
