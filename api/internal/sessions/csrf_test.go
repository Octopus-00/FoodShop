package sessions

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestVerifyCSRFToken(t *testing.T) {
	// Secrets déterministes exclusivement fictifs ; aucune génération de session.
	raw := make([]byte, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256(raw)
	otherRaw := bytes.Repeat([]byte{0xff}, 32)
	otherToken := base64.RawURLEncoding.EncodeToString(otherRaw)
	otherDigest := sha256.Sum256(otherRaw)
	textDigest := sha256.Sum256([]byte(token))
	for _, tc := range []struct {
		name  string
		token string
		hash  []byte
		want  error
	}{
		{"A_R_valid_raw_hash", token, digest[:], nil},
		{"B_other_hash", token, otherDigest[:], ErrInvalidCSRFToken},
		{"C_empty", "", digest[:], ErrInvalidCSRFToken},
		{"D_42_characters", token[:42], digest[:], ErrInvalidCSRFToken},
		{"E_44_characters", token + "A", digest[:], ErrInvalidCSRFToken},
		{"F_padding", token + "=", digest[:], ErrInvalidCSRFToken},
		{"G_invalid_alphabet", "!" + token[1:], digest[:], ErrInvalidCSRFToken},
		{"H_leading_space", " " + token, digest[:], ErrInvalidCSRFToken},
		{"I_trailing_space", token + " ", digest[:], ErrInvalidCSRFToken},
		{"J_internal_space", token[:20] + " " + token[21:], digest[:], ErrInvalidCSRFToken},
		{"K_newline", token[:20] + "\n" + token[21:], digest[:], ErrInvalidCSRFToken},
		{"K_carriage_return", token[:20] + "\r" + token[21:], digest[:], ErrInvalidCSRFToken},
		{"K_appended_newline", token + "\n", digest[:], ErrInvalidCSRFToken},
		{"L_noncanonical_bits", token[:42] + "B", digest[:], ErrInvalidCSRFToken},
		{"M_31_bytes", base64.RawURLEncoding.EncodeToString(make([]byte, 31)), digest[:], ErrInvalidCSRFToken},
		{"N_33_bytes", base64.RawURLEncoding.EncodeToString(make([]byte, 33)), digest[:], ErrInvalidCSRFToken},
		{"O_nil_hash", token, nil, errInvalidCSRFHash},
		{"P_31_byte_hash", token, make([]byte, 31), errInvalidCSRFHash},
		{"Q_33_byte_hash", token, make([]byte, 33), errInvalidCSRFHash},
		{"S_text_hash_rejected", token, textDigest[:], ErrInvalidCSRFToken},
		{"T_other_session_token", otherToken, digest[:], ErrInvalidCSRFToken},
		{"url_alphabet_valid", otherToken, otherDigest[:], nil},
		{"oversized", strings.Repeat("A", 10000), digest[:], ErrInvalidCSRFToken},
		{"internal_error_priority", "", nil, errInvalidCSRFHash},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := bytes.Clone(tc.hash)
			err := verifyCSRFToken(tc.token, tc.hash)
			if !errors.Is(err, tc.want) {
				t.Fatal("résultat de vérification incorrect")
			}
			if tc.want == errInvalidCSRFHash && errors.Is(err, ErrInvalidCSRFToken) {
				t.Fatal("incohérence interne confondue avec une erreur client")
			}
			if !bytes.Equal(before, tc.hash) {
				t.Fatal("empreinte attendue modifiée")
			}
		})
	}
}

func TestCSRFNoncanonicalTrailingBits(t *testing.T) {
	canonical := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	// Le dernier A devient B : seuls les bits inutilisés changent. Le décodeur
	// permissif rend les mêmes octets ; Strict rejette réellement ces bits.
	noncanonical := canonical[:42] + "B"
	raw, err := base64.RawURLEncoding.DecodeString(noncanonical)
	if err != nil || len(raw) != 32 || !bytes.Equal(raw, make([]byte, 32)) {
		t.Fatal("le cas non canonique ne décode pas comme prévu")
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(noncanonical); err == nil {
		t.Fatal("Strict accepte des bits de fin non canoniques")
	}
	if base64.RawURLEncoding.EncodeToString(raw) == noncanonical {
		t.Fatal("le réencodage ne révèle pas la forme non canonique")
	}
	digest := sha256.Sum256(raw)
	if !errors.Is(verifyCSRFToken(noncanonical, digest[:]), ErrInvalidCSRFToken) {
		t.Fatal("forme non canonique acceptée")
	}
}

func TestCSRFErrorsDoNotExposeSecrets(t *testing.T) {
	raw := bytes.Repeat([]byte{0x91}, 32)
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256(raw)
	for _, expected := range [][]byte{bytes.Repeat([]byte{0x72}, 32), bytes.Repeat([]byte{0x73}, 31)} {
		err := verifyCSRFToken(token, expected)
		if err == nil {
			t.Fatal("erreur attendue absente")
		}
		for _, secret := range []string{token, string(raw), string(expected), string(digest[:]),
			hex.EncodeToString(expected), hex.EncodeToString(digest[:]),
			base64.RawURLEncoding.EncodeToString(expected), base64.RawURLEncoding.EncodeToString(digest[:])} {
			if strings.Contains(err.Error(), secret) {
				t.Fatal("erreur contenant une donnée sensible")
			}
		}
	}
}
