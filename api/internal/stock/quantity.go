package stock

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrInvalidQuantity = errors.New("invalid stock quantity")

// Quantity représente exactement NUMERIC(12,3), zéro inclus. La Quantity des
// commandes impose une quantité strictement positive ; un stock courant, lui,
// peut légitimement valoir zéro.
type Quantity struct{ milliUnits int64 }

func ParseQuantity(value string) (Quantity, error) {
	if value == "" || strings.TrimSpace(value) != value || strings.HasPrefix(value, "-") {
		return Quantity{}, ErrInvalidQuantity
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && (parts[1] == "" || len(parts[1]) > 3)) {
		return Quantity{}, ErrInvalidQuantity
	}
	for _, part := range parts {
		for _, character := range part {
			if character < '0' || character > '9' {
				return Quantity{}, ErrInvalidQuantity
			}
		}
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole > 999_999_999 {
		return Quantity{}, ErrInvalidQuantity
	}
	fractionText := ""
	if len(parts) == 2 {
		fractionText = parts[1]
	}
	fractionText += strings.Repeat("0", 3-len(fractionText))
	fraction, err := strconv.ParseInt(fractionText, 10, 64)
	if err != nil {
		return Quantity{}, ErrInvalidQuantity
	}
	return Quantity{milliUnits: whole*1000 + fraction}, nil
}

func (quantity Quantity) PostgreSQLString() string {
	return fmt.Sprintf("%d.%03d", quantity.milliUnits/1000, quantity.milliUnits%1000)
}

func (quantity Quantity) Equal(other Quantity) bool { return quantity.milliUnits == other.milliUnits }

func (quantity Quantity) GreaterThan(other Quantity) bool {
	return quantity.milliUnits > other.milliUnits
}

func (quantity Quantity) LessThan(other Quantity) bool { return quantity.milliUnits < other.milliUnits }

func (quantity Quantity) absoluteDifference(other Quantity) Quantity {
	difference := quantity.milliUnits - other.milliUnits
	if difference < 0 {
		difference = -difference
	}
	return Quantity{milliUnits: difference}
}
