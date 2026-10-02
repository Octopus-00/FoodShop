package catalog

import (
	"crypto/sha256"
	"encoding/base64"
)

const imageRevisionBytes = 12 // 96 bits, 16 caractères Base64URL sans padding.

// imageRevision transforme la clé Storage interne en version opaque stable.
// Seule cette valeur tronquée peut traverser le contrat Catalogue.
func imageRevision(imagePath *string) *string {
	if imagePath == nil {
		return nil
	}
	digest := sha256.Sum256([]byte(*imagePath))
	value := base64.RawURLEncoding.EncodeToString(digest[:imageRevisionBytes])
	return &value
}

func validImageRevision(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(decoded) == imageRevisionBytes &&
		base64.RawURLEncoding.EncodeToString(decoded) == value
}
