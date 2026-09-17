package orders

import (
	"errors"
	"testing"
)

func TestParseQuantityValid(t *testing.T) {
	tests := []struct {
		input      string
		milliUnits int64
	}{
		{"1", 1000},
		{"1.000", 1000},
		{"1.5", 1500},
		{"1.50", 1500},
		{"1.500", 1500},
		{"0.001", 1},
		{"0.125", 125},
		{"999999999.999", 999_999_999_999},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			quantity, err := ParseQuantity(test.input)
			if err != nil {
				t.Fatalf("ParseQuantity(%q): %v", test.input, err)
			}
			if quantity.milliUnits != test.milliUnits {
				t.Fatalf("milliUnits=%d, attendu %d", quantity.milliUnits, test.milliUnits)
			}
		})
	}
}

func TestParseQuantityInvalid(t *testing.T) {
	tests := []struct {
		input string
		want  error
	}{
		{"", ErrInvalidQuantitySyntax},
		{" ", ErrInvalidQuantitySyntax},
		{" 1", ErrInvalidQuantitySyntax},
		{"1 ", ErrInvalidQuantitySyntax},
		{"0", ErrNonPositiveQuantity},
		{"0.000", ErrNonPositiveQuantity},
		{"-1", ErrNonPositiveQuantity},
		{"-0.001", ErrNonPositiveQuantity},
		{"1.0001", ErrQuantityPrecision},
		{"1e3", ErrInvalidQuantitySyntax},
		{"NaN", ErrInvalidQuantitySyntax},
		{"Inf", ErrInvalidQuantitySyntax},
		{"+1", ErrInvalidQuantitySyntax},
		{"1,5", ErrInvalidQuantitySyntax},
		{"abc", ErrInvalidQuantitySyntax},
		{"1.", ErrInvalidQuantitySyntax},
		{".1", ErrInvalidQuantitySyntax},
		{"1.2.3", ErrInvalidQuantitySyntax},
		{"1000000000", ErrQuantityOutOfRange},
		{"999999999.9999", ErrQuantityPrecision},
		{"999999999999999999999999", ErrQuantityOutOfRange},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			_, err := ParseQuantity(test.input)
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue %v", err, test.want)
			}
		})
	}
}

func TestValidateQuantityForUnit(t *testing.T) {
	decimal, err := ParseQuantity("0.750")
	if err != nil {
		t.Fatal(err)
	}
	integer, err := ParseQuantity("1.000")
	if err != nil {
		t.Fatal(err)
	}
	fractionalCount, err := ParseQuantity("1.500")
	if err != nil {
		t.Fatal(err)
	}

	for _, unit := range []string{"KG", "G", "L", "ML"} {
		t.Run(unit+"_decimal", func(t *testing.T) {
			if err := ValidateQuantityForUnit(decimal, unit); err != nil {
				t.Fatalf("%s a refusé une quantité décimale : %v", unit, err)
			}
		})
	}
	for _, unit := range []string{"PIECE", "BOUTEILLE", "COLIS"} {
		t.Run(unit+"_integer", func(t *testing.T) {
			if err := ValidateQuantityForUnit(integer, unit); err != nil {
				t.Fatalf("%s a refusé une quantité entière : %v", unit, err)
			}
		})
		t.Run(unit+"_fractional", func(t *testing.T) {
			if err := ValidateQuantityForUnit(fractionalCount, unit); !errors.Is(err, ErrFractionalQuantity) {
				t.Fatalf("erreur=%v, attendue %v", err, ErrFractionalQuantity)
			}
		})
	}

	if err := ValidateQuantityForUnit(integer, "UNKNOWN"); !errors.Is(err, ErrUnknownUnit) {
		t.Fatalf("unité inconnue : erreur=%v", err)
	}
	if err := ValidateQuantityForUnit(Quantity{}, "KG"); !errors.Is(err, ErrNonPositiveQuantity) {
		t.Fatalf("Quantity zéro : erreur=%v", err)
	}
}

func TestValidatePackageV2Quantity(t *testing.T) {
	integer := mustQuantity(t, "2")
	fractional := mustQuantity(t, "1.5")
	for _, unit := range []string{"PIECE", "COLIS", "BOUTEILLE", "KG"} {
		t.Run(unit+"_integer", func(t *testing.T) {
			if err := ValidatePackageV2Quantity(integer, unit); err != nil {
				t.Fatal(err)
			}
		})
		t.Run(unit+"_fractional", func(t *testing.T) {
			if err := ValidatePackageV2Quantity(fractional, unit); !errors.Is(err, ErrFractionalQuantity) {
				t.Fatalf("error=%v", err)
			}
		})
	}
	for _, unit := range []string{"G", "L", "ML", "UNKNOWN"} {
		if err := ValidatePackageV2Quantity(integer, unit); !errors.Is(err, ErrUnsupportedProductUnit) {
			t.Fatalf("unit=%s error=%v", unit, err)
		}
	}
}

func TestQuantityMeetsMinimumCount(t *testing.T) {
	integer, _ := ParseQuantity("3")
	fractional, _ := ParseQuantity("3.5")
	if !integer.MeetsMinimumCount(3) || integer.MeetsMinimumCount(4) ||
		integer.MeetsMinimumCount(0) || fractional.MeetsMinimumCount(3) ||
		(Quantity{}).MeetsMinimumCount(1) {
		t.Fatal("minimum package-count comparison is not strict and inclusive")
	}
}

func TestValidatePackageV2ProductRequiresPositiveKGWeight(t *testing.T) {
	quantity := mustQuantity(t, "1")
	valid, zero, negative := "1.500", "0", "-1"
	if err := ValidatePackageV2Product(quantity, "KG", &valid); err != nil {
		t.Fatal(err)
	}
	for _, weight := range []*string{nil, &zero, &negative} {
		if err := ValidatePackageV2Product(quantity, "KG", weight); !errors.Is(err, ErrInvalidPackageWeight) {
			t.Fatalf("weight=%v error=%v", weight, err)
		}
	}
}

func TestQuantityPostgreSQLString(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{"1", "1.000"},
		{"1.5", "1.500"},
		{"0.125", "0.125"},
		{"999999999.999", "999999999.999"},
	} {
		t.Run(test.input, func(t *testing.T) {
			quantity, err := ParseQuantity(test.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := quantity.PostgreSQLString(); got != test.want {
				t.Fatalf("PostgreSQLString=%q, attendu %q", got, test.want)
			}
		})
	}
}

func TestQuantityPostgreSQLRoundTrip(t *testing.T) {
	for _, input := range []string{"0.001", "0.125", "1", "1.5", "42.042", "999999999.999"} {
		t.Run(input, func(t *testing.T) {
			first, err := ParseQuantity(input)
			if err != nil {
				t.Fatal(err)
			}
			second, err := ParseQuantity(first.PostgreSQLString())
			if err != nil {
				t.Fatal(err)
			}
			if first != second {
				t.Fatalf("round-trip différent : première=%v seconde=%v", first, second)
			}
		})
	}
}
