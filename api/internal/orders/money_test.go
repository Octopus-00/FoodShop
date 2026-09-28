package orders

import (
	"errors"
	"math"
	"math/big"
	"reflect"
	"testing"
)

// Les vecteurs financiers ciblent les propriétés d'exactitude : aucune opération ne passe par
// float, l'ordre des lignes ne change pas les totaux et les opérandes big.Int ne sont jamais
// aliasés.
func TestNewUnitPriceCents(t *testing.T) {
	for _, value := range []int32{1, 199, math.MaxInt32} {
		if got, err := NewUnitPriceCents(value); err != nil || got != UnitPriceCents(value) {
			t.Fatalf("prix %d refusé: got=%d err=%v", value, got, err)
		}
	}
	for _, value := range []int32{0, -1, math.MinInt32} {
		if _, err := NewUnitPriceCents(value); !errors.Is(err, ErrInvalidUnitPrice) {
			t.Fatalf("prix %d: erreur=%v", value, err)
		}
	}
}

func TestParseVATRate(t *testing.T) {
	for _, test := range []struct {
		input  string
		scaled int32
		text   string
	}{
		{"0", 0, "0.00"}, {"0.00", 0, "0.00"}, {"2.6", 260, "2.60"},
		{"2.60", 260, "2.60"}, {"8.10", 810, "8.10"}, {"999.99", 99_999, "999.99"},
	} {
		rate, err := ParseVATRate(test.input)
		if err != nil || rate.hundredthsOfPercent != test.scaled || rate.PostgreSQLString() != test.text {
			t.Fatalf("ParseVATRate(%q)=%+v,%v texte=%q", test.input, rate, err, rate.PostgreSQLString())
		}
	}

	for _, test := range []struct {
		input string
		want  error
	}{
		{"", ErrInvalidVATRateSyntax}, {" 8.10", ErrInvalidVATRateSyntax}, {"8.10 ", ErrInvalidVATRateSyntax},
		{"-0.01", ErrNegativeVATRate}, {"1.001", ErrVATRatePrecision}, {"1e2", ErrInvalidVATRateSyntax},
		{"NaN", ErrInvalidVATRateSyntax}, {"Inf", ErrInvalidVATRateSyntax}, {"1,2", ErrInvalidVATRateSyntax},
		{"+1", ErrInvalidVATRateSyntax}, {"abc", ErrInvalidVATRateSyntax}, {"1000", ErrVATRateOutOfRange},
	} {
		if _, err := ParseVATRate(test.input); !errors.Is(err, test.want) {
			t.Fatalf("ParseVATRate(%q): erreur=%v attendue=%v", test.input, err, test.want)
		}
	}
}

func TestExactLineAmount(t *testing.T) {
	quantity := mustQuantity(t, "0.125")
	price := mustPrice(t, 199)
	amount, err := ExactLineAmount(quantity, price)
	if err != nil || amount.PostgreSQLString() != "24.875" {
		t.Fatalf("montant=%q err=%v", amount.PostgreSQLString(), err)
	}

	maximumQuantity := mustQuantity(t, "999999999.999")
	maximumPrice := mustPrice(t, math.MaxInt32)
	nearLimit, err := ExactLineAmount(maximumQuantity, maximumPrice)
	if err != nil || nearLimit.milliCents.Cmp(maxLineMilliCents) > 0 {
		t.Fatalf("montant maximal des opérandes refusé: %v", err)
	}
	if _, err := newExactAmount(new(big.Int).Add(maxLineMilliCents, big.NewInt(1)), maxLineMilliCents); !errors.Is(err, ErrExactAmountOutOfRange) {
		t.Fatalf("dépassement ligne: %v", err)
	}
}

func TestRoundToCents(t *testing.T) {
	for _, test := range []struct {
		milli string
		want  string
	}{
		{"499", "0"}, {"500", "1"}, {"501", "1"},
		{"24499", "24"}, {"24500", "25"}, {"24501", "25"},
	} {
		amount := exactForTest(t, test.milli)
		got, err := RoundToCents(amount)
		if err != nil || got.PostgreSQLString() != test.want {
			t.Fatalf("arrondi %s=%s err=%v, attendu %s", test.milli, got.PostgreSQLString(), err, test.want)
		}
	}

	overflowing := exactForTest(t, "999999999999999999999999")
	if _, err := RoundToCents(overflowing); !errors.Is(err, ErrCentsOutOfRange) {
		t.Fatalf("arrondi hors NUMERIC(21,0): %v", err)
	}
}

func TestParseCents(t *testing.T) {
	for _, value := range []string{"0", "1", "790", "999999999999999999999"} {
		amount, err := ParseCents(value)
		if err != nil || amount.PostgreSQLString() != value {
			t.Fatalf("ParseCents(%q)=%q,%v", value, amount.PostgreSQLString(), err)
		}
	}

	for _, value := range []string{"", "00", "01", "-1", "+1", "1.0", " 1", "1 ", "1e2", "abc"} {
		if _, err := ParseCents(value); !errors.Is(err, ErrInvalidCentsSyntax) {
			t.Fatalf("ParseCents(%q): erreur=%v attendue=%v", value, err, ErrInvalidCentsSyntax)
		}
	}
	if _, err := ParseCents("1000000000000000000000"); !errors.Is(err, ErrCentsOutOfRange) {
		t.Fatalf("ParseCents hors NUMERIC(21,0): %v", err)
	}
}

func TestCentsSubtractIsExactAndDoesNotMutateOperands(t *testing.T) {
	amount, err := ParseCents("215")
	if err != nil {
		t.Fatal(err)
	}
	previous, err := ParseCents("108")
	if err != nil {
		t.Fatal(err)
	}
	difference, err := amount.Subtract(previous)
	if err != nil || difference.PostgreSQLString() != "107" {
		t.Fatalf("différence=%s err=%v", difference.PostgreSQLString(), err)
	}
	if amount.PostgreSQLString() != "215" || previous.PostgreSQLString() != "108" {
		t.Fatalf("opérandes mutés=%s/%s", amount.PostgreSQLString(), previous.PostgreSQLString())
	}
	if _, err := previous.Subtract(amount); !errors.Is(err, ErrCentsOutOfRange) {
		t.Fatalf("soustraction négative: %v", err)
	}
}

func TestLineTTCCentsMatchesCreditNoteMigrationVectors(t *testing.T) {
	for _, test := range []struct {
		quantity string
		price    int32
		vat      string
		want     string
	}{
		{"2.000", 225, "8.10", "486"},
		{"3.250", 225, "8.10", "790"},
		{"0.001", 1499, "2.60", "1"},
		{"0.001", 500, "0", "1"},
		{"1.000", 100, "8.50", "109"},
		{"0.500", 199, "8.10", "108"},
		{"1.000", 199, "8.10", "215"},
		{"0.001", 1, "0", "0"},
	} {
		amount, err := LineTTCCents(mustQuantity(t, test.quantity), mustPrice(t, test.price), mustRate(t, test.vat))
		if err != nil || amount.PostgreSQLString() != test.want {
			t.Fatalf("LineTTCCents(%s,%d,%s)=%s,%v attendu=%s", test.quantity, test.price,
				test.vat, amount.PostgreSQLString(), err, test.want)
		}
	}
}

func TestLineTTCCentsMarginalMatchesCreditNoteMigration(t *testing.T) {
	first, err := LineTTCCents(mustQuantity(t, "0.500"), mustPrice(t, 199), mustRate(t, "8.10"))
	if err != nil {
		t.Fatal(err)
	}
	full, err := LineTTCCents(mustQuantity(t, "1.000"), mustPrice(t, 199), mustRate(t, "8.10"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := full.Subtract(first)
	if err != nil {
		t.Fatal(err)
	}
	total, err := first.add(second)
	if err != nil || first.PostgreSQLString() != "108" || full.PostgreSQLString() != "215" ||
		second.PostgreSQLString() != "107" || total.PostgreSQLString() != "215" {
		t.Fatalf("split=%s+%s=%s full=%s err=%v", first.PostgreSQLString(), second.PostgreSQLString(),
			total.PostgreSQLString(), full.PostgreSQLString(), err)
	}
}

func TestRoundToFiveCents(t *testing.T) {
	for _, test := range []struct {
		exactMilliCents string
		wantCents       string
	}{
		{"0", "0"}, {"1000", "0"}, {"2000", "0"}, {"3000", "5"},
		{"4000", "5"}, {"5000", "5"}, {"6000", "5"}, {"7000", "5"},
		{"8000", "10"}, {"9000", "10"},
		{"17370000", "17370"}, {"17371000", "17370"}, {"17372000", "17370"},
		{"17373000", "17375"}, {"17374000", "17375"}, {"17375000", "17375"},
		{"17376000", "17375"}, {"17377000", "17375"}, {"17378000", "17380"},
		{"17379000", "17380"},
	} {
		got, err := RoundToFiveCents(exactForTest(t, test.exactMilliCents))
		if err != nil || got.PostgreSQLString() != test.wantCents {
			t.Fatalf("arrondi 0.05 de %s=%s err=%v, attendu %s", test.exactMilliCents,
				got.PostgreSQLString(), err, test.wantCents)
		}
	}

	overflowing := exactForTest(t, "999999999999999999999999")
	if _, err := RoundToFiveCents(overflowing); !errors.Is(err, ErrCentsOutOfRange) {
		t.Fatalf("arrondi 0.05 hors NUMERIC(21,0): %v", err)
	}
}

func TestRoundTTCToFiveCentsAndSignedDelta(t *testing.T) {
	for _, test := range []struct {
		raw, final string
		delta      CashRoundingCents
	}{
		{"15490", "15490", 0}, {"15491", "15490", -1}, {"15492", "15490", -2},
		{"15493", "15495", 2}, {"15494", "15495", 1}, {"15495", "15495", 0},
		{"15496", "15495", -1}, {"15497", "15495", -2}, {"15498", "15500", 2},
		{"15499", "15500", 1},
	} {
		raw, _ := new(big.Int).SetString(test.raw, 10)
		final, delta, err := roundTTCToFiveCents(Cents{value: *raw}, Cents{})
		if err != nil || final.PostgreSQLString() != test.final || delta != test.delta {
			t.Fatalf("TTC brut %s => %s delta=%d err=%v, attendu %s/%d", test.raw,
				final.PostgreSQLString(), delta, err, test.final, test.delta)
		}
	}
	for _, invalid := range []int64{-3, 3} {
		if _, err := newCashRoundingCents(invalid); !errors.Is(err, ErrInvalidCashRounding) {
			t.Fatalf("delta %d accepté: %v", invalid, err)
		}
	}
}

func TestCalculateTotalsRealOrderRoundsFinalTTC(t *testing.T) {
	totals, err := CalculateTotals([]PricedLine{
		{mustQuantity(t, "10.000"), mustPrice(t, 355), mustRate(t, "2.60")},
		{mustQuantity(t, "10.000"), mustPrice(t, 1155), mustRate(t, "2.60")},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertTotals(t, totals, "15100.000", "15100", "393", "15495")
	if totals.CashRoundingCents != 2 || totals.TTCRoundingPolicy != TTCRoundingPolicyCash005 {
		t.Fatalf("arrondi réel=%d policy=%s", totals.CashRoundingCents, totals.TTCRoundingPolicy)
	}
}

func TestCalculateTotalsRoundsOnlyAfterExactSum(t *testing.T) {
	zeroRate := mustRate(t, "0.00")
	lines := []PricedLine{
		{Quantity: mustQuantity(t, "0.001"), UnitPrice: mustPrice(t, 500), VATRate: zeroRate},
		{Quantity: mustQuantity(t, "0.001"), UnitPrice: mustPrice(t, 500), VATRate: zeroRate},
	}
	totals, err := CalculateTotals(lines)
	if err != nil {
		t.Fatal(err)
	}
	assertTotals(t, totals, "1.000", "0", "0", "0")
	if len(totals.VAT) != 1 || totals.VAT[0].TaxableBaseCents.PostgreSQLString() != "1" {
		t.Fatalf("groupe TVA incorrect: %+v", totals.VAT)
	}
}

func TestCalculateTotalsVAT(t *testing.T) {
	tests := []struct {
		name    string
		lines   []PricedLine
		htExact string
		ht, vat string
		ttc     string
		groups  []string
	}{
		{"zero", []PricedLine{{mustQuantity(t, "1"), mustPrice(t, 100), mustRate(t, "0.00")}}, "100.000", "100", "0", "100", []string{"0.00:100.000:0"}},
		{"reduced_fraction", []PricedLine{{mustQuantity(t, "0.125"), mustPrice(t, 199), mustRate(t, "2.60")}}, "24.875", "25", "1", "25", []string{"2.60:24.875:1"}},
		{"normal_fraction", []PricedLine{{mustQuantity(t, "0.125"), mustPrice(t, 199), mustRate(t, "8.10")}}, "24.875", "25", "2", "25", []string{"8.10:24.875:2"}},
		{"same_rate_once", []PricedLine{{mustQuantity(t, "1"), mustPrice(t, 6), mustRate(t, "8.10")}, {mustQuantity(t, "1"), mustPrice(t, 6), mustRate(t, "8.10")}}, "12.000", "10", "1", "10", []string{"8.10:12.000:1"}},
		{"multiple_rates", []PricedLine{{mustQuantity(t, "1"), mustPrice(t, 10000), mustRate(t, "8.10")}, {mustQuantity(t, "1"), mustPrice(t, 10000), mustRate(t, "2.60")}, {mustQuantity(t, "1"), mustPrice(t, 100), mustRate(t, "0.00")}}, "20100.000", "20100", "1070", "21170", []string{"0.00:100.000:0", "2.60:10000.000:260", "8.10:10000.000:810"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			totals, err := CalculateTotals(test.lines)
			if err != nil {
				t.Fatal(err)
			}
			assertTotals(t, totals, test.htExact, test.ht, test.vat, test.ttc)
			if got := describeVAT(totals.VAT); !reflect.DeepEqual(got, test.groups) {
				t.Fatalf("groupes=%v attendus=%v", got, test.groups)
			}
		})
	}
}

func TestCalculateTotalsIsOrderIndependent(t *testing.T) {
	lines := []PricedLine{
		{mustQuantity(t, "0.125"), mustPrice(t, 199), mustRate(t, "8.10")},
		{mustQuantity(t, "1.500"), mustPrice(t, 333), mustRate(t, "2.60")},
		{mustQuantity(t, "2"), mustPrice(t, 50), mustRate(t, "8.10")},
	}
	forward, err := CalculateTotals(lines)
	if err != nil {
		t.Fatal(err)
	}
	reversed, err := CalculateTotals([]PricedLine{lines[2], lines[1], lines[0]})
	if err != nil {
		t.Fatal(err)
	}
	if !sameTotals(forward, reversed) {
		t.Fatalf("résultat dépendant de l'ordre: forward=%+v reversed=%+v", forward, reversed)
	}
}

func TestCalculateTotalsLimitsAndInvalidInput(t *testing.T) {
	if _, err := CalculateTotals(nil); !errors.Is(err, ErrEmptyPricedLines) {
		t.Fatalf("liste vide: %v", err)
	}
	if _, err := CalculateTotals([]PricedLine{{Quantity: Quantity{}, UnitPrice: mustPrice(t, 1), VATRate: mustRate(t, "0")}}); !errors.Is(err, ErrNonPositiveQuantity) {
		t.Fatalf("quantité invalide: %v", err)
	}

	maximumLineWithVAT := PricedLine{mustQuantity(t, "999999999.999"), mustPrice(t, math.MaxInt32), mustRate(t, "999.99")}
	if _, err := CalculateTotals([]PricedLine{maximumLineWithVAT}); err != nil {
		t.Fatalf("calcul big.Int proche des limites refusé: %v", err)
	}
	maximumLine := PricedLine{mustQuantity(t, "999999999.999"), mustPrice(t, math.MaxInt32), mustRate(t, "0")}
	nearTotalLimit := make([]PricedLine, 465)
	for index := range nearTotalLimit {
		nearTotalLimit[index] = maximumLine
	}
	if _, err := CalculateTotals(nearTotalLimit); err != nil {
		t.Fatalf("total proche de NUMERIC(24,3) refusé: %v", err)
	}
	lines := make([]PricedLine, 466)
	for index := range lines {
		lines[index] = maximumLine
	}
	if _, err := CalculateTotals(lines); !errors.Is(err, ErrExactAmountOutOfRange) {
		t.Fatalf("dépassement NUMERIC(24,3): %v", err)
	}
	if _, err := newCents(new(big.Int).Add(maxCents, big.NewInt(1))); !errors.Is(err, ErrCentsOutOfRange) {
		t.Fatalf("dépassement NUMERIC(21,0): %v", err)
	}
}

func TestMoneyPostgreSQLFormatsAndCopies(t *testing.T) {
	exact := exactForTest(t, "24875")
	if exact.PostgreSQLString() != "24.875" || exactForTest(t, "1000").PostgreSQLString() != "1.000" {
		t.Fatal("format ExactAmount incorrect")
	}
	cents, err := newCents(big.NewInt(4000))
	if err != nil || cents.PostgreSQLString() != "4000" {
		t.Fatalf("format Cents incorrect: %q %v", cents.PostgreSQLString(), err)
	}
	copyOfExact := exact
	copyOfExact.milliCents.Add(&copyOfExact.milliCents, big.NewInt(1))
	if exact.PostgreSQLString() != "24.875" {
		t.Fatal("ExactAmount original muté par une opération sur sa copie")
	}
}

func TestExactPackageV2LineAmount(t *testing.T) {
	weight1500 := "1.500"
	for _, test := range []struct {
		name, unit, quantity string
		weight               *string
		price                int32
		want                 string
	}{
		{"piece", "PIECE", "3", nil, 400, "1200.000"},
		{"colis", "COLIS", "2", nil, 2500, "5000.000"},
		{"bouteille", "BOUTEILLE", "6", nil, 350, "2100.000"},
		{"kg", "KG", "2", &weight1500, 3500, "10500.000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := ExactPackageV2LineAmount(mustQuantity(t, test.quantity), test.unit, test.weight, mustPrice(t, test.price))
			if err != nil || got.PostgreSQLString() != test.want {
				t.Fatalf("got=%s err=%v want=%s", got.PostgreSQLString(), err, test.want)
			}
		})
	}
}

func TestExactPackageV2LineAmountKeepsFractionalCentsUntilTotals(t *testing.T) {
	weight := "0.001"
	exact, err := ExactPackageV2LineAmount(mustQuantity(t, "1"), "KG", &weight, mustPrice(t, 1499))
	if err != nil || exact.PostgreSQLString() != "1.499" {
		t.Fatalf("exact=%s err=%v", exact.PostgreSQLString(), err)
	}
	totals, err := CalculateExactTotals([]ExactPricedLine{{LineHTExact: exact, VATRate: mustRate(t, "2.60")}})
	if err != nil || totals.TotalHTExact.PostgreSQLString() != "1.499" || totals.VAT[0].TaxableBaseExact.PostgreSQLString() != "1.499" {
		t.Fatalf("totals=%+v err=%v", totals, err)
	}
}

func exactForTest(t *testing.T, milli string) ExactAmount {
	t.Helper()
	value, ok := new(big.Int).SetString(milli, 10)
	if !ok {
		t.Fatal("fixture ExactAmount invalide")
	}
	amount, err := newExactAmount(value, maxTotalMilliCents)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func mustQuantity(t *testing.T, value string) Quantity {
	t.Helper()
	quantity, err := ParseQuantity(value)
	if err != nil {
		t.Fatal(err)
	}
	return quantity
}

func mustPrice(t *testing.T, value int32) UnitPriceCents {
	t.Helper()
	price, err := NewUnitPriceCents(value)
	if err != nil {
		t.Fatal(err)
	}
	return price
}

func mustRate(t *testing.T, value string) VATRate {
	t.Helper()
	rate, err := ParseVATRate(value)
	if err != nil {
		t.Fatal(err)
	}
	return rate
}

func assertTotals(t *testing.T, totals Totals, exact, ht, vat, ttc string) {
	t.Helper()
	if totals.TotalHTExact.PostgreSQLString() != exact || totals.TotalHTCents.PostgreSQLString() != ht ||
		totals.TotalVATCents.PostgreSQLString() != vat || totals.TotalTTCCents.PostgreSQLString() != ttc {
		t.Fatalf("totaux=%s/%s/%s/%s attendus=%s/%s/%s/%s", totals.TotalHTExact.PostgreSQLString(),
			totals.TotalHTCents.PostgreSQLString(), totals.TotalVATCents.PostgreSQLString(), totals.TotalTTCCents.PostgreSQLString(),
			exact, ht, vat, ttc)
	}
}

func describeVAT(groups []VATTotal) []string {
	result := make([]string, len(groups))
	for index, group := range groups {
		result[index] = group.Rate.PostgreSQLString() + ":" + group.TaxableBaseExact.PostgreSQLString() + ":" + group.VATCents.PostgreSQLString()
	}
	return result
}

func sameTotals(left, right Totals) bool {
	if !left.TotalHTExact.Equal(right.TotalHTExact) || !left.TotalHTCents.Equal(right.TotalHTCents) ||
		!left.TotalVATCents.Equal(right.TotalVATCents) || left.CashRoundingCents != right.CashRoundingCents ||
		!left.TotalTTCCents.Equal(right.TotalTTCCents) || left.TTCRoundingPolicy != right.TTCRoundingPolicy || len(left.VAT) != len(right.VAT) {
		return false
	}
	for index := range left.VAT {
		if left.VAT[index].Rate != right.VAT[index].Rate || !left.VAT[index].TaxableBaseExact.Equal(right.VAT[index].TaxableBaseExact) ||
			!left.VAT[index].TaxableBaseCents.Equal(right.VAT[index].TaxableBaseCents) || !left.VAT[index].VATCents.Equal(right.VAT[index].VATCents) {
			return false
		}
	}
	return true
}
