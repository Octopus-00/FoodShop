package orders

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

const maxCheckoutBody = 16 * 1024

var errInvalidCheckoutIdempotencyHeader = errors.New("invalid checkout idempotency header")
var errDuplicateCheckoutJSONField = errors.New("duplicate checkout JSON field")

// decodeCheckoutRequest applique uniquement les règles du protocole HTTP :
// media type JSON, taille bornée, objet UTF-8, champs connus et valeur unique.
func decodeCheckoutRequest(w http.ResponseWriter, r *http.Request, destination *checkoutRequestDTO) bool {
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 || !isCheckoutJSONContentType(contentTypes[0]) {
		writeCheckoutError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}

	payload, err := io.ReadAll(io.LimitReader(r.Body, maxCheckoutBody+1))
	if len(payload) > maxCheckoutBody {
		writeCheckoutError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeInvalidCheckoutRequest(w)
		return false
	}
	if err := rejectDuplicateCheckoutJSONFields(json.NewDecoder(bytes.NewReader(payload))); err != nil {
		writeInvalidCheckoutRequest(w)
		return false
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeInvalidCheckoutRequest(w)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeInvalidCheckoutRequest(w)
		return false
	}
	return true
}

// rejectDuplicateCheckoutJSONFields parcourt récursivement une valeur JSON.
// encoding/json accepterait sinon une propriété répétée en gardant la dernière,
// ce qui rendrait la requête ambiguë entre intermédiaires et serveur.
func rejectDuplicateCheckoutJSONFields(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, composite := token.(json.Delim)
	if !composite {
		return nil
	}

	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid checkout JSON object key")
			}
			if _, exists := seen[key]; exists {
				return errDuplicateCheckoutJSONField
			}
			seen[key] = struct{}{}
			if err := rejectDuplicateCheckoutJSONFields(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := rejectDuplicateCheckoutJSONFields(decoder); err != nil {
				return err
			}
		}
	default:
		return errors.New("invalid checkout JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}

func isCheckoutJSONContentType(value string) bool {
	mediaType, parameters, err := mime.ParseMediaType(value)
	if err != nil || mediaType != "application/json" {
		return false
	}
	if len(parameters) == 0 {
		return true
	}
	charset, ok := parameters["charset"]
	return len(parameters) == 1 && ok && strings.EqualFold(charset, "utf-8")
}

// readCheckoutIdempotencyKey consulte la liste brute : Header.Get masquerait
// plusieurs lignes Idempotency-Key en ne rendant que la première valeur.
func readCheckoutIdempotencyKey(r *http.Request) (string, error) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) != 1 {
		return "", errInvalidCheckoutIdempotencyHeader
	}
	return values[0], nil
}
