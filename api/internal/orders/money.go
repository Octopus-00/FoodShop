package orders

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrInvalidUnitPrice      = errors.New("unit price must be greater than zero")
	ErrInvalidVATRateSyntax  = errors.New("invalid VAT rate syntax")
	ErrNegativeVATRate       = errors.New("VAT rate must not be negative")
	ErrVATRatePrecision      = errors.New("VAT rate must have at most two decimal places")
	ErrVATRateOutOfRange     = errors.New("VAT rate exceeds NUMERIC(5,2)")
	ErrExactAmountOutOfRange = errors.New("exact amount exceeds PostgreSQL capacity")
	ErrInvalidCentsSyntax    = errors.New("invalid cents amount syntax")
	ErrCentsOutOfRange       = errors.New("cents amount exceeds NUMERIC(21,0)")
	ErrEmptyPricedLines      = errors.New("priced lines must not be empty")
	ErrInvalidCashRounding   = errors.New("cash rounding must be between -2 and 2 cents")
)

type TTCRoundingPolicy string

const (
	TTCRoundingPolicyCent    TTCRoundingPolicy = "CENT"
	TTCRoundingPolicyCash005 TTCRoundingPolicy = "CASH_0_05"
)

var (
	// Les capacités reproduisent les NUMERIC persistés. Les calculs restent en
	// big.Int jusqu'à leur conversion contrôlée vers ces domaines bornés.
	maxLineMilliCents      = decimalMaximum(22)
	maxTotalMilliCents     = decimalMaximum(24)
	maxCents               = decimalMaximum(21)
	thousand               = big.NewInt(1000)
	fiveThousand           = big.NewInt(5000)
	twoThousandFiveHundred = big.NewInt(2500)
	vatDenominator         = big.NewInt(10_000_000)
	vatHalfDenominator     = big.NewInt(5_000_000)
)

// UnitPriceCents distingue le prix unitaire HT, exprimé en centimes et borné
// par int32, des montants calculés qui peuvent dépasser cette capacité.
type UnitPriceCents int32

// ExactAmount conserve des millièmes de centime. big.Int reste privé et toutes
// les opérations travaillent sur des copies afin d'éviter sa mutation partagée.
type ExactAmount struct {
	milliCents big.Int
}

// Cents représente un montant final entier compatible avec NUMERIC(21,0).
type Cents struct {
	value big.Int
}

// CashRoundingCents représente exclusivement l'écart signé appliqué au TTC
// brut. Sa plage fermée empêche de confondre cet écart avec un montant fiscal.
type CashRoundingCents int16

// VATRate conserve des centièmes de pourcentage : 8.10 % devient 810.
type VATRate struct {
	hundredthsOfPercent int32
}

type PricedLine struct {
	Quantity  Quantity
	UnitPrice UnitPriceCents
	VATRate   VATRate
}

// ExactPricedLine transporte une base HT déjà calculée selon le modèle de prix
// de la ligne. CalculateTotals peut ainsi agréger LEGACY et PACKAGE_V2 sans
// recalcul ni arrondi intermédiaire.
type ExactPricedLine struct {
	LineHTExact ExactAmount
	VATRate     VATRate
}

type VATTotal struct {
	Rate             VATRate
	TaxableBaseExact ExactAmount
	TaxableBaseCents Cents
	VATCents         Cents
}

type Totals struct {
	TotalHTExact      ExactAmount
	TotalHTCents      Cents
	TotalVATCents     Cents
	CashRoundingCents CashRoundingCents
	TotalTTCCents     Cents
	TTCRoundingPolicy TTCRoundingPolicy
	VAT               []VATTotal
}

func NewUnitPriceCents(value int32) (UnitPriceCents, error) {
	if value <= 0 {
		return 0, ErrInvalidUnitPrice
	}
	return UnitPriceCents(value), nil
}

// ParseVATRate accepte une notation décimale ordinaire sans espaces ni signe.
// La partie fractionnaire est complétée à deux chiffres, sans aucun arrondi.
func ParseVATRate(value string) (VATRate, error) {
	if value == "" || strings.TrimSpace(value) != value {
		return VATRate{}, ErrInvalidVATRateSyntax
	}
	if strings.HasPrefix(value, "-") {
		unsigned := strings.TrimPrefix(value, "-")
		if isUnsignedDecimal(unsigned, 2) {
			return VATRate{}, ErrNegativeVATRate
		}
		return VATRate{}, ErrInvalidVATRateSyntax
	}

	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && parts[1] == "") {
		return VATRate{}, ErrInvalidVATRateSyntax
	}
	if len(parts) == 2 && len(parts[1]) > 2 {
		return VATRate{}, ErrVATRatePrecision
	}
	if !isUnsignedDecimal(value, 2) {
		return VATRate{}, ErrInvalidVATRateSyntax
	}

	whole, err := strconv.ParseInt(parts[0], 10, 32)
	if err != nil || whole > 999 {
		return VATRate{}, ErrVATRateOutOfRange
	}
	fractionText := ""
	if len(parts) == 2 {
		fractionText = parts[1]
	}
	fractionText += strings.Repeat("0", 2-len(fractionText))
	fraction, err := strconv.ParseInt(fractionText, 10, 32)
	if err != nil {
		return VATRate{}, ErrInvalidVATRateSyntax
	}
	scaled := whole*100 + fraction
	if scaled > 99_999 {
		return VATRate{}, ErrVATRateOutOfRange
	}
	return VATRate{hundredthsOfPercent: int32(scaled)}, nil
}

func isUnsignedDecimal(value string, maximumScale int) bool {
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && (parts[1] == "" || len(parts[1]) > maximumScale)) {
		return false
	}
	for _, part := range parts {
		for _, character := range part {
			if character < '0' || character > '9' {
				return false
			}
		}
	}
	return true
}

func (rate VATRate) PostgreSQLString() string {
	return fmt.Sprintf("%d.%02d", rate.hundredthsOfPercent/100, rate.hundredthsOfPercent%100)
}

// ExactLineAmount multiplie directement les milli-unités par les cents unitaires.
// Le résultat est donc déjà exprimé en millièmes de centime et n'est pas arrondi.
func ExactLineAmount(quantity Quantity, price UnitPriceCents) (ExactAmount, error) {
	if quantity.milliUnits <= 0 {
		return ExactAmount{}, ErrNonPositiveQuantity
	}
	if price <= 0 {
		return ExactAmount{}, ErrInvalidUnitPrice
	}
	result := new(big.Int).Mul(big.NewInt(quantity.milliUnits), big.NewInt(int64(price)))
	return newExactAmount(result, maxLineMilliCents)
}

// ExactPackageV2LineAmount valorise un nombre entier de conditionnements. Pour
// KG, le poids d'un conditionnement multiplie le prix au kilo ; il provient du
// Product courant lors du repricing ou du snapshot pour une lecture historique.
// Le poids reste une chaîne décimale exacte jusqu'à son parsing en milli-unités.
func ExactPackageV2LineAmount(quantity Quantity, unit string, packageWeightKG *string, price UnitPriceCents) (ExactAmount, error) {
	if err := ValidatePackageV2Product(quantity, unit, packageWeightKG); err != nil {
		return ExactAmount{}, err
	}
	if price <= 0 {
		return ExactAmount{}, ErrInvalidUnitPrice
	}
	if unit != "KG" {
		return ExactLineAmount(quantity, price)
	}
	weight, err := ParseQuantity(*packageWeightKG)
	if err != nil {
		return ExactAmount{}, ErrInvalidPackageWeight
	}
	packages := quantity.milliUnits / milliUnitsPerUnit
	result := new(big.Int).Mul(big.NewInt(packages), big.NewInt(weight.milliUnits))
	result.Mul(result, big.NewInt(int64(price)))
	return newExactAmount(result, maxLineMilliCents)
}

func newExactAmount(milliCents, maximum *big.Int) (ExactAmount, error) {
	if milliCents.Sign() < 0 || milliCents.Cmp(maximum) > 0 {
		return ExactAmount{}, ErrExactAmountOutOfRange
	}
	var value big.Int
	value.Set(milliCents)
	return ExactAmount{milliCents: value}, nil
}

func (amount ExactAmount) add(other ExactAmount) (ExactAmount, error) {
	sum := new(big.Int).Add(&amount.milliCents, &other.milliCents)
	return newExactAmount(sum, maxTotalMilliCents)
}

func (amount ExactAmount) PostgreSQLString() string {
	return formatScaled(&amount.milliCents, 3)
}

func (amount ExactAmount) Equal(other ExactAmount) bool {
	return amount.milliCents.Cmp(&other.milliCents) == 0
}

func newCents(value *big.Int) (Cents, error) {
	if value.Sign() < 0 || value.Cmp(maxCents) > 0 {
		return Cents{}, ErrCentsOutOfRange
	}
	var copied big.Int
	copied.Set(value)
	return Cents{value: copied}, nil
}

// ParseCents accepte la forme entière canonique renvoyée par PostgreSQL pour
// un NUMERIC(21,0) non négatif. Les signes, espaces et zéros initiaux sont
// refusés afin que la représentation textuelle soit unique.
func ParseCents(value string) (Cents, error) {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return Cents{}, ErrInvalidCentsSyntax
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return Cents{}, ErrInvalidCentsSyntax
		}
	}
	parsed, ok := new(big.Int).SetString(value, 10)
	if !ok {
		return Cents{}, ErrInvalidCentsSyntax
	}
	return newCents(parsed)
}

func (amount Cents) add(other Cents) (Cents, error) {
	return newCents(new(big.Int).Add(&amount.value, &other.value))
}

// Subtract calcule une différence exacte sans muter ses opérandes. Un résultat
// négatif est refusé par le même invariant que toute autre construction Cents.
func (amount Cents) Subtract(previous Cents) (Cents, error) {
	return newCents(new(big.Int).Sub(&amount.value, &previous.value))
}

func (amount Cents) PostgreSQLString() string {
	return amount.value.String()
}

func (amount Cents) Equal(other Cents) bool {
	return amount.value.Cmp(&other.value) == 0
}

func newCashRoundingCents(value int64) (CashRoundingCents, error) {
	if value < -2 || value > 2 {
		return 0, ErrInvalidCashRounding
	}
	return CashRoundingCents(value), nil
}

func (amount CashRoundingCents) PostgreSQLString() string {
	return strconv.FormatInt(int64(amount), 10)
}

func exactFromCents(amount Cents) (ExactAmount, error) {
	return newExactAmount(new(big.Int).Mul(&amount.value, thousand), maxTotalMilliCents)
}

func roundTTCToFiveCents(totalHT, totalVAT Cents) (Cents, CashRoundingCents, error) {
	grossBeforeCash, err := totalHT.add(totalVAT)
	if err != nil {
		return Cents{}, 0, err
	}
	grossExact, err := exactFromCents(grossBeforeCash)
	if err != nil {
		return Cents{}, 0, err
	}
	totalTTC, err := RoundToFiveCents(grossExact)
	if err != nil {
		return Cents{}, 0, err
	}
	deltaValue := new(big.Int).Sub(&totalTTC.value, &grossBeforeCash.value)
	if !deltaValue.IsInt64() {
		return Cents{}, 0, ErrInvalidCashRounding
	}
	cashRounding, err := newCashRoundingCents(deltaValue.Int64())
	return totalTTC, cashRounding, err
}

// AtLeastInt64 compare le montant à un seuil exprimé en centimes sans passer
// par une chaîne ou un float. La comparaison reste mathématiquement correcte
// pour tout int64, y compris un seuil négatif.
func (amount Cents) AtLeastInt64(minimum int64) bool {
	return amount.value.Cmp(big.NewInt(minimum)) >= 0
}

// RoundToCents applique l'arrondi commercial PostgreSQL des valeurs positives.
// L'erreur couvre le cas où NUMERIC(24,3) s'arrondit hors de NUMERIC(21,0).
func RoundToCents(amount ExactAmount) (Cents, error) {
	rounded := new(big.Int).Add(&amount.milliCents, big.NewInt(500))
	rounded.Quo(rounded, thousand)
	return newCents(rounded)
}

// LineTTCCents calcule le TTC historique d'une ligne au centime : le HT exact
// et sa TVA sont arrondis séparément, sans appliquer l'arrondi espèces.
func LineTTCCents(quantity Quantity, unitPrice UnitPriceCents, vatRate VATRate) (Cents, error) {
	exactHT, err := ExactLineAmount(quantity, unitPrice)
	if err != nil {
		return Cents{}, err
	}
	roundedHT, err := RoundToCents(exactHT)
	if err != nil {
		return Cents{}, err
	}
	vat, err := calculateVAT(exactHT, vatRate)
	if err != nil {
		return Cents{}, err
	}
	return roundedHT.add(vat)
}

// LineTTCCentsForPricingModel conserve le calcul marginal historique des
// Credit Notes tout en appliquant le poids snapshoté aux lignes PACKAGE_V2.
func LineTTCCentsForPricingModel(quantity Quantity, unit string, pricingModel LinePricingModel, packageWeightKG *string, unitPrice UnitPriceCents, vatRate VATRate) (Cents, error) {
	var exactHT ExactAmount
	var err error
	if pricingModel == "" || pricingModel == LinePricingModelLegacy {
		exactHT, err = ExactLineAmount(quantity, unitPrice)
	} else if pricingModel == LinePricingModelPackageV2 {
		exactHT, err = ExactPackageV2LineAmount(quantity, unit, packageWeightKG, unitPrice)
	} else {
		return Cents{}, ErrUnsupportedProductUnit
	}
	if err != nil {
		return Cents{}, err
	}
	roundedHT, err := RoundToCents(exactHT)
	if err != nil {
		return Cents{}, err
	}
	vat, err := calculateVAT(exactHT, vatRate)
	if err != nil {
		return Cents{}, err
	}
	return roundedHT.add(vat)
}

// RoundToFiveCents applique une seule fois l'arrondi espèces suisse au total
// HT exact. Les millièmes de centime restent entiers pendant tout le calcul.
func RoundToFiveCents(amount ExactAmount) (Cents, error) {
	rounded := new(big.Int).Add(&amount.milliCents, twoThousandFiveHundred)
	rounded.Quo(rounded, fiveThousand)
	rounded.Mul(rounded, big.NewInt(5))
	return newCents(rounded)
}

// GrossUnitPrice calcule le TTC informatif d'une unité au centime. L'arrondi
// espèces s'applique uniquement au total HT d'une commande, jamais à ce prix
// unitaire de catalogue.
func GrossUnitPrice(price UnitPriceCents, rate VATRate) (Cents, error) {
	quantity, err := ParseQuantity("1.000")
	if err != nil {
		return Cents{}, err
	}
	exact, err := ExactLineAmount(quantity, price)
	if err != nil {
		return Cents{}, err
	}
	ht, err := RoundToCents(exact)
	if err != nil {
		return Cents{}, err
	}
	vat, err := calculateVAT(exact, rate)
	if err != nil {
		return Cents{}, err
	}
	return ht.add(vat)
}

// CalculateTotals recalcule toutes les lignes et agrège d'abord les bases exactes.
// Les groupes TVA sont triés par taux afin que le résultat soit déterministe.
func CalculateTotals(lines []PricedLine) (Totals, error) {
	if len(lines) == 0 {
		return Totals{}, ErrEmptyPricedLines
	}

	exactLines := make([]ExactPricedLine, len(lines))
	for index, line := range lines {
		lineAmount, err := ExactLineAmount(line.Quantity, line.UnitPrice)
		if err != nil {
			return Totals{}, err
		}
		exactLines[index] = ExactPricedLine{LineHTExact: lineAmount, VATRate: line.VATRate}
	}
	return CalculateExactTotals(exactLines)
}

// CalculateExactTotals agrège les bases exactes déjà valorisées, sans sommer
// les line_total_cents arrondis. Le HT global est arrondi à 0,05 CHF ; chaque
// taux TVA conserve sa propre base exacte et produit un seul arrondi au centime.
func CalculateExactTotals(lines []ExactPricedLine) (Totals, error) {
	if len(lines) == 0 {
		return Totals{}, ErrEmptyPricedLines
	}
	totalExact, _ := newExactAmount(big.NewInt(0), maxTotalMilliCents)
	groups := make(map[int32]ExactAmount)
	for _, line := range lines {
		lineAmount := line.LineHTExact
		var err error
		totalExact, err = totalExact.add(lineAmount)
		if err != nil {
			return Totals{}, err
		}
		group := groups[line.VATRate.hundredthsOfPercent]
		group, err = group.add(lineAmount)
		if err != nil {
			return Totals{}, err
		}
		groups[line.VATRate.hundredthsOfPercent] = group
	}

	totalHT, err := RoundToFiveCents(totalExact)
	if err != nil {
		return Totals{}, err
	}
	totalVAT, _ := newCents(big.NewInt(0))

	rates := make([]int, 0, len(groups))
	for rate := range groups {
		rates = append(rates, int(rate))
	}
	sort.Ints(rates)

	vatTotals := make([]VATTotal, 0, len(rates))
	for _, scaledRate := range rates {
		rate := VATRate{hundredthsOfPercent: int32(scaledRate)}
		base := groups[int32(scaledRate)]
		baseCents, err := RoundToCents(base)
		if err != nil {
			return Totals{}, err
		}
		vatCents, err := calculateVAT(base, rate)
		if err != nil {
			return Totals{}, err
		}
		totalVAT, err = totalVAT.add(vatCents)
		if err != nil {
			return Totals{}, err
		}
		vatTotals = append(vatTotals, VATTotal{Rate: rate, TaxableBaseExact: base,
			TaxableBaseCents: baseCents, VATCents: vatCents})
	}

	totalTTC, cashRounding, err := roundTTCToFiveCents(totalHT, totalVAT)
	if err != nil {
		return Totals{}, err
	}
	return Totals{TotalHTExact: totalExact, TotalHTCents: totalHT,
		TotalVATCents: totalVAT, CashRoundingCents: cashRounding, TotalTTCCents: totalTTC,
		TTCRoundingPolicy: TTCRoundingPolicyCash005, VAT: vatTotals}, nil
}

func calculateVAT(base ExactAmount, rate VATRate) (Cents, error) {
	// base est en millièmes de centime et rate en centièmes de pourcentage.
	// Le dénominateur 10^7 ramène leur produit en centimes ; sa moitié impose
	// l'arrondi supérieur lorsque le résultat positif tombe exactement à mi-pas.
	numerator := new(big.Int).Mul(&base.milliCents, big.NewInt(int64(rate.hundredthsOfPercent)))
	numerator.Add(numerator, vatHalfDenominator)
	numerator.Quo(numerator, vatDenominator)
	return newCents(numerator)
}

func formatScaled(value *big.Int, scale int) string {
	digits := value.String()
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale+1-len(digits)) + digits
	}
	separator := len(digits) - scale
	return digits[:separator] + "." + digits[separator:]
}

func decimalMaximum(precision int64) *big.Int {
	maximum := new(big.Int).Exp(big.NewInt(10), big.NewInt(precision), nil)
	return maximum.Sub(maximum, big.NewInt(1))
}
