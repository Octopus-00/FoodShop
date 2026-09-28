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

// ValidateQuantityForUnit préserve la granularité LEGACY : les anciennes unités
// de masse et de volume acceptent les millièmes, tandis que les unités
// dénombrables exigent un multiple exact de 1000 milli-unités. PACKAGE_V2 passe
// par ValidatePackageV2Quantity et impose des conditionnements entiers, même KG.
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

// ValidatePackageV2Quantity applique le contrat des nouvelles lignes : toutes
// les unités représentent un nombre entier de conditionnements.
func ValidatePackageV2Quantity(quantity Quantity, unit string) error {
	switch unit {
	case "PIECE", "COLIS", "BOUTEILLE", "KG":
		return ValidatePackageV2Count(quantity)
	default:
		return ErrUnsupportedProductUnit
	}
}

// ValidatePackageV2Count valide la partie de la requête indépendante du
// Product, avant que son unité autoritaire soit chargée.
func ValidatePackageV2Count(quantity Quantity) error {
	if quantity.milliUnits <= 0 {
		return ErrNonPositiveQuantity
	}
	if quantity.milliUnits > maxWholeUnits*milliUnitsPerUnit+999 {
		return ErrQuantityOutOfRange
	}
	if quantity.milliUnits%milliUnitsPerUnit != 0 {
		return ErrFractionalQuantity
	}
	return nil
}

// MeetsMinimumCount compare une quantité PACKAGE_V2 à un nombre minimal de
// conditionnements sans exposer sa représentation interne en milli-unités.
// Une valeur non positive ou fractionnaire ne peut jamais satisfaire un seuil.
func (quantity Quantity) MeetsMinimumCount(minimum int32) bool {
	return minimum > 0 && quantity.milliUnits > 0 &&
		quantity.milliUnits%milliUnitsPerUnit == 0 &&
		quantity.milliUnits >= int64(minimum)*milliUnitsPerUnit
}

// ValidatePackageV2Product complète la granularité avec le poids autoritaire
// requis pour un conditionnement KG. Un poids informatif non-KG est ignoré.
func ValidatePackageV2Product(quantity Quantity, unit string, weightKG *string) error {
	if err := ValidatePackageV2Quantity(quantity, unit); err != nil {
		return err
	}
	if unit != "KG" {
		return nil
	}
	if weightKG == nil {
		return ErrInvalidPackageWeight
	}
	if _, err := ParseQuantity(*weightKG); err != nil {
		return ErrInvalidPackageWeight
	}
	return nil
}

// ValidateQuantityForPricingModel maintient la granularité historique des
// snapshots LEGACY et ferme PACKAGE_V2 aux conditionnements entiers.
func ValidateQuantityForPricingModel(quantity Quantity, unit string, pricingModel LinePricingModel) error {
	if pricingModel == "" || pricingModel == LinePricingModelLegacy {
		return ValidateQuantityForUnit(quantity, unit)
	}
	if pricingModel == LinePricingModelPackageV2 {
		return ValidatePackageV2Quantity(quantity, unit)
	}
	return ErrUnsupportedProductUnit
}

// PostgreSQLString produit la forme canonique destinée à NUMERIC(12,3).
// %03d ajoute les zéros nécessaires pour écrire toujours trois décimales.
func (quantity Quantity) PostgreSQLString() string {
	whole := quantity.milliUnits / milliUnitsPerUnit
	fraction := quantity.milliUnits % milliUnitsPerUnit
	return fmt.Sprintf("%d.%03d", whole, fraction)
}
