package orders

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	ErrDuplicateCheckoutProduct = errors.New("duplicate checkout product")
	ErrInvalidIdempotencyKey    = errors.New("invalid idempotency key")
)

// CheckoutItemIdentity contient exclusivement les données Item contrôlées par
// le client qui participent à l'identité d'une requête Checkout.
type CheckoutItemIdentity struct {
	ProductID int64
	Quantity  Quantity
}

// CanonicalCheckoutHash produit le SHA-256 d'un format binaire versionné.
// Format : magic/version, marqueur Company, Company ID éventuel, nombre d'Items,
// puis pour chaque Item trié : Product ID, longueur et quantité canonique UTF-8.
// Les entiers sont encodés en big-endian, ce qui supprime toute ambiguïté de
// concaténation et rend le format indépendant de l'architecture de la machine.
// La version sépare ce format de ses évolutions futures. Le hash compare des
// demandes logiques ; il ne remplace ni l'authentification ni l'autorisation.
func CanonicalCheckoutHash(companyID *int64, items []CheckoutItemIdentity) ([32]byte, error) {
	ordered := append([]CheckoutItemIdentity(nil), items...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ProductID < ordered[j].ProductID })
	for index := 1; index < len(ordered); index++ {
		if ordered[index-1].ProductID == ordered[index].ProductID {
			return [32]byte{}, ErrDuplicateCheckoutProduct
		}
	}

	canonical := make([]byte, 0, 32+len(ordered)*24)
	canonical = append(canonical, []byte("FOODSHOP-CHECKOUT")...)
	canonical = append(canonical, 1) // version du format canonique
	if companyID == nil {
		canonical = append(canonical, 0)
	} else {
		canonical = append(canonical, 1)
		canonical = appendInt64(canonical, *companyID)
	}
	canonical = appendUint32(canonical, uint32(len(ordered)))
	for _, item := range ordered {
		quantity := item.Quantity.PostgreSQLString()
		canonical = appendInt64(canonical, item.ProductID)
		canonical = appendUint32(canonical, uint32(len(quantity)))
		canonical = append(canonical, quantity...)
	}
	return sha256.Sum256(canonical), nil
}

func appendInt64(destination []byte, value int64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	return append(destination, encoded[:]...)
}

func appendUint32(destination []byte, value uint32) []byte {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], value)
	return append(destination, encoded[:]...)
}

// ValidateIdempotencyKey applique le contrat domaine sans dépendre de HTTP.
// La valeur n'est jamais normalisée silencieusement.
func ValidateIdempotencyKey(key string) error {
	if key == "" || !utf8.ValidString(key) || strings.TrimSpace(key) != key || utf8.RuneCountInString(key) > 128 {
		return ErrInvalidIdempotencyKey
	}
	return nil
}
