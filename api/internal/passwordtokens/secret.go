package passwordtokens

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const secretBytes = 32

// GenerateSecret remet le secret Base64URL à la couche qui construit le lien,
// mais ne fournit au stockage que son SHA-256. La base ne conserve donc pas la
// valeur qui permettrait d'utiliser directement un lien intercepté depuis elle.
func GenerateSecret() (string, []byte, error) {
	// crypto/rand rend le secret imprévisible ; contrairement à un mot de passe
	// humain, cette entropie permet d'utiliser SHA-256 sans dérivation lente.
	secret := make([]byte, secretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(secret)
	digest := sha256.Sum256(secret)
	return raw, digest[:], nil
}

func HashSecret(raw string) ([]byte, error) {
	// Le décodage strict et le réencodage imposent une représentation canonique :
	// toutes les variantes malformées convergent vers l'erreur publique neutre.
	secret, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(secret) != secretBytes || base64.RawURLEncoding.EncodeToString(secret) != raw {
		return nil, ErrInvalidToken
	}
	digest := sha256.Sum256(secret)
	return digest[:], nil
}
