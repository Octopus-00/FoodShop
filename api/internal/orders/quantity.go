// Package orders contient les primitives et règles métier propres aux commandes.
package orders

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Les erreurs sentinelles permettent au futur Service de classer un échec avec
// errors.Is sans dépendre du texte de l'erreur ni d'un détail PostgreSQL.
var (
	ErrInvalidQuantitySyntax = errors.New("invalid quantity syntax")
	ErrNonPositiveQuantity   = errors.New("quantity must be greater than zero")
	ErrQuantityPrecision     = errors.New("quantity must have at most three decimal places")
	ErrQuantityOutOfRange    = errors.New("quantity exceeds NUMERIC(12,3)")
	ErrFractionalQuantity    = errors.New("quantity must be an integer for this unit")
	ErrUnknownUnit           = errors.New("unknown product unit")
)

const (
	milliUnitsPerUnit int64 = 1000
	maxWholeUnits     int64 = 999_999_999
)

// Quantity représente une quantité exacte en milli-unités. Son champ privé
// empêche le code extérieur au package orders de construire une valeur arbitraire.
// Le maximum correspond exactement à NUMERIC(12,3) : neuf chiffres entiers et
// trois chiffres décimaux.
type Quantity struct {
	milliUnits int64
}

// ParseQuantity transforme une écriture décimale ordinaire en milli-unités,
// sans float et sans arrondi. Les espaces, signes, exposants et virgules sont
// refusés : le texte reçu doit déjà être dans sa forme lexicale attendue.
func ParseQuantity(value string) (Quantity, error) {
	if value == "" || strings.TrimSpace(value) != value {
		return Quantity{}, ErrInvalidQuantitySyntax
	}

	unsigned := value
	negative := strings.HasPrefix(unsigned, "-")
	if negative {
		unsigned = strings.TrimPrefix(unsigned, "-")
	}

	parts := strings.Split(unsigned, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && parts[1] == "") {
		return Quantity{}, ErrInvalidQuantitySyntax
	}
	if len(parts) == 2 && len(parts[1]) > 3 {
		return Quantity{}, ErrQuantityPrecision
	}

	for _, part := range parts {
		for _, character := range part {
			if character < '0' || character > '9' {
				return Quantity{}, ErrInvalidQuantitySyntax
			}
		}
	}
	if negative {
		return Quantity{}, ErrNonPositiveQuantity
	}

	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole > maxWholeUnits {
		return Quantity{}, ErrQuantityOutOfRange
	}

	fractionText := ""
	if len(parts) == 2 {
		fractionText = parts[1]
	}
	fractionText += strings.Repeat("0", 3-len(fractionText))
	fraction, err := strconv.ParseInt(fractionText, 10, 64)
	if err != nil {
		return Quantity{}, ErrInvalidQuantitySyntax
	}

	milliUnits := whole*milliUnitsPerUnit + fraction
	if milliUnits <= 0 {
		return Quantity{}, ErrNonPositiveQuantity
	}

	return Quantity{milliUnits: milliUnits}, nil
}

// ValidateQuantityForUnit applique la granularité de vente FoodShop. Les unités
// de masse et de volume acceptent les millièmes ; les unités dénombrables
// exigent un multiple exact de 1000 milli-unités.
func ValidateQuantityForUnit(quantity Quantity, unit string) error {
	if quantity.milliUnits <= 0 {
		return ErrNonPositiveQuantity
	}
	if quantity.milliUnits > maxWholeUnits*milliUnitsPerUnit+999 {
		return ErrQuantityOutOfRange
	}

	switch unit {
	case "KG", "G", "L", "ML":
		return nil
	case "PIECE", "BOUTEILLE", "COLIS":
		if quantity.milliUnits%milliUnitsPerUnit != 0 {
			return ErrFractionalQuantity
		}
		return nil
	default:
		return ErrUnknownUnit
	}
}

// PostgreSQLString produit la forme canonique destinée à NUMERIC(12,3).
// %03d ajoute les zéros nécessaires pour écrire toujours trois décimales.
func (quantity Quantity) PostgreSQLString() string {
	whole := quantity.milliUnits / milliUnitsPerUnit
	fraction := quantity.milliUnits % milliUnitsPerUnit
	return fmt.Sprintf("%d.%03d", whole, fraction)
}
