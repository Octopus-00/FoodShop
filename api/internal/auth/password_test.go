// Les tests utilisent le package auth_test pour exercer l'API publique comme
// un appelant externe, sans HTTP ni base de données. Toutes les données sont fictives.
package auth_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"foodshop/api/internal/auth"
	"golang.org/x/crypto/argon2"
)

// Un test Go s'appelle TestXxx et reçoit *testing.T pour signaler ses échecs.
// A vérifie le format et les paramètres indépendamment du parseur de production.
func TestHashPasswordFormat(t *testing.T) {
	const password = "secret fictif pour test A"
	encoded, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal("HashPassword a retourné une erreur")
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" ||
		parts[2] != "v=19" || parts[3] != "m=19456,t=2,p=1" {
		t.Fatal("format ou paramètres différents du profil FoodShop")
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		t.Fatal("sel invalide")
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) != 32 {
		t.Fatal("empreinte invalide")
	}
	// Un calcul direct avec les paramètres littéraux évite qu'une même erreur
	// de paramètres dans HashPassword et VerifyPassword passe un simple aller-retour.
	want := argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
	if !bytes.Equal(key, want) {
		t.Fatal("le résultat ne correspond pas au calcul Argon2id de référence")
	}
}

// B contrôle le sel lui-même : un format différent ne suffirait pas à prouver
// que les deux hachages ont utilisé un sel différent.
func TestHashPasswordRandomSalt(t *testing.T) {
	first, err := auth.HashPassword("secret fictif identique")
	if err != nil {
		t.Fatal("premier hachage en échec")
	}
	second, err := auth.HashPassword("secret fictif identique")
	if err != nil {
		t.Fatal("second hachage en échec")
	}
	firstParts, secondParts := strings.Split(first, "$"), strings.Split(second, "$")
	if len(firstParts) != 6 || len(secondParts) != 6 {
		t.Fatal("format invalide")
	}
	if first == second || firstParts[4] == secondParts[4] {
		t.Fatal("les deux hachages doivent utiliser des sels indépendants")
	}
}

// C et D distinguent un secret correct d'un mauvais secret : aucun des deux
// cas ne doit produire une erreur de parsing pour une empreinte valide.
func TestVerifyPassword(t *testing.T) {
	const password = "  secret fictif avec accents é et espaces  "
	encoded, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal("préparation de l'empreinte impossible")
	}
	cases := []struct {
		name     string
		password string
		want     bool
	}{
		{"C_correct", password, true},
		{"D_incorrect", "autre secret fictif", false},
		{"espaces_conserves", strings.TrimSpace(password), false},
	}
	// t.Run crée un sous-test nommé ; chaque cas dispose de son propre résultat.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := auth.VerifyPassword(tc.password, encoded)
			if err != nil || got != tc.want {
				t.Fatalf("vérification inattendue : résultat=%v, erreur=%v", got, err)
			}
		})
	}
}

// E à K testent des entrées corrompues sans calcul Argon2id attendu.
// Les paramètres gigantesques doivent être refusés avant toute allocation coûteuse.
// Les erreurs sentinelles sont vérifiées avec errors.Is, sans dépendre de leur texte.
func TestVerifyPasswordInvalidHashes(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, 16))
	key := base64.RawStdEncoding.EncodeToString(make([]byte, 32))
	encode := func(algorithm, version, parameters, saltPart, keyPart string) string {
		return "$" + strings.Join([]string{algorithm, version, parameters, saltPart, keyPart}, "$")
	}
	validShape := encode("argon2id", "v=19", "m=19456,t=2,p=1", salt, key)
	cases := []struct {
		name string
		hash string
		want error
	}{
		{"E_empty", "", auth.ErrInvalidHashFormat},
		{"E_missing_parts", "$argon2id$v=19", auth.ErrInvalidHashFormat},
		{"E_missing_separator", strings.TrimPrefix(validShape, "$"), auth.ErrInvalidHashFormat},
		{"E_extra_part", validShape + "$extra", auth.ErrInvalidHashFormat},
		{"E_oversized", strings.Repeat("x", 257), auth.ErrInvalidHashFormat},
		{"F_algorithm", encode("argon2i", "v=19", "m=19456,t=2,p=1", salt, key), auth.ErrUnsupportedAlgorithm},
		{"G_version", encode("argon2id", "v=16", "m=19456,t=2,p=1", salt, key), auth.ErrUnsupportedVersion},
		{"G_version_text", encode("argon2id", "v=abc", "m=19456,t=2,p=1", salt, key), auth.ErrUnsupportedVersion},
		{"G_version_noncanonical", encode("argon2id", "v=019", "m=19456,t=2,p=1", salt, key), auth.ErrUnsupportedVersion},
		{"G_version_overflow", encode("argon2id", "v=999999999999", "m=19456,t=2,p=1", salt, key), auth.ErrUnsupportedVersion},
		{"I_salt_base64", encode("argon2id", "v=19", "m=19456,t=2,p=1", "!", key), auth.ErrInvalidHashEncoding},
		{"I_key_base64", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt, "!"), auth.ErrInvalidHashEncoding},
		{"I_padding", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt+"==", key), auth.ErrInvalidHashEncoding},
		{"I_newline", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt+"\n", key), auth.ErrInvalidHashEncoding},
		{"I_noncanonical_bits", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt[:21]+"B", key), auth.ErrInvalidHashEncoding},
		{"J_short_salt", encode("argon2id", "v=19", "m=19456,t=2,p=1", base64.RawStdEncoding.EncodeToString(make([]byte, 15)), key), auth.ErrInvalidSaltLength},
		{"J_long_salt", encode("argon2id", "v=19", "m=19456,t=2,p=1", base64.RawStdEncoding.EncodeToString(make([]byte, 17)), key), auth.ErrInvalidSaltLength},
		{"J_empty_salt", encode("argon2id", "v=19", "m=19456,t=2,p=1", "", key), auth.ErrInvalidSaltLength},
		{"K_short_key", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt, base64.RawStdEncoding.EncodeToString(make([]byte, 31))), auth.ErrInvalidKeyLength},
		{"K_long_key", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt, base64.RawStdEncoding.EncodeToString(make([]byte, 33))), auth.ErrInvalidKeyLength},
		{"K_empty_key", encode("argon2id", "v=19", "m=19456,t=2,p=1", salt, ""), auth.ErrInvalidKeyLength},
	}
	for _, parameters := range []string{
		"m=0,t=2,p=1", "m=19455,t=2,p=1", "m=19457,t=2,p=1",
		"m=4294967295,t=2,p=1", "m=4294967296,t=2,p=1",
		"m=-1,t=2,p=1", "m=019456,t=2,p=1", "m=+19456,t=2,p=1",
		"m=19456,t=0,p=1", "m=19456,t=1,p=1", "m=19456,t=4294967295,p=1",
		"m=19456,t=2,p=0", "m=19456,t=2,p=256",
		"m=19456,t=2", "m=19456,t=2,p=1,x=1",
		"t=2,m=19456,p=1", "m=19456,t=2,t=1", "m=abc,t=2,p=1",
	} {
		cases = append(cases, struct {
			name string
			hash string
			want error
		}{"H_" + parameters, encode("argon2id", "v=19", parameters, salt, key), auth.ErrInvalidHashParameters})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := auth.VerifyPassword("secret fictif", tc.hash)
			if ok || !errors.Is(err, tc.want) {
				t.Fatalf("empreinte invalide : résultat=%v, erreur=%v, attendu=%v", ok, err, tc.want)
			}
		})
	}
}

// L : le composant cryptographique accepte le vide. Le futur service décidera
// s'il le refuse ; ici il doit se comporter comme toute autre suite d'octets.
func TestEmptyPassword(t *testing.T) {
	encoded, err := auth.HashPassword("")
	if err != nil {
		t.Fatal("le composant ne doit pas imposer de mot de passe non vide")
	}
	ok, err := auth.VerifyPassword("", encoded)
	if err != nil || !ok {
		t.Fatal("le mot de passe vide doit correspondre à sa propre empreinte")
	}
	ok, err = auth.VerifyPassword("non vide", encoded)
	if err != nil || ok {
		t.Fatal("un mot de passe non vide ne doit pas correspondre à l'empreinte du vide")
	}
}
