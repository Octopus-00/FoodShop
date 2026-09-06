package orders

import (
	"errors"
	"math"
	"math/big"
	"reflect"
	"testing"
)

func TestValidateCheckoutRequestItemCount(t *testing.T) {
	for _, test := range []struct {
		name  string
		count int
		want  error
	}{
		{name: "empty", count: 0, want: ErrEmptyOrderItems},
		{name: "one", count: 1},
		{name: "maximum", count: 150},
		{name: "too_many", count: 151, want: ErrTooManyItems},
	} {
		t.Run(test.name, func(t *testing.T) {
			items := make([]CheckoutItemRequest, test.count)
			for index := range items {
				items[index] = CheckoutItemRequest{ProductID: int64(index + 1), Quantity: "1"}
			}
			parsed, err := ValidateCheckoutRequest(CheckoutRequest{IdempotencyKey: "key", Items: items})
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.want == nil && len(parsed.Items) != test.count {
				t.Fatalf("Items parsés=%d, attendus=%d", len(parsed.Items), test.count)
			}
		})
	}
}

func TestValidateCheckoutRequestFields(t *testing.T) {
	validCompanyID := int64(7)
	tests := []struct {
		name    string
		request CheckoutRequest
		want    error
	}{
		{name: "valid_without_company", request: checkoutRequestForValidation()},
		{name: "valid_with_company", request: CheckoutRequest{IdempotencyKey: "key", CompanyID: &validCompanyID, Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1.250"}}}},
		{name: "invalid_key", request: CheckoutRequest{IdempotencyKey: " key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}}}, want: ErrInvalidIdempotencyKey},
		{name: "zero_product", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 0, Quantity: "1"}}}, want: ErrInvalidProductID},
		{name: "negative_product", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: -1, Quantity: "1"}}}, want: ErrInvalidProductID},
		{name: "duplicate", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}, {ProductID: 1, Quantity: "2"}}}, want: ErrDuplicateCheckoutProduct},
		{name: "zero_quantity", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "0"}}}, want: ErrNonPositiveQuantity},
		{name: "negative_quantity", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "-1"}}}, want: ErrNonPositiveQuantity},
		{name: "quantity_precision", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1.0001"}}}, want: ErrQuantityPrecision},
		{name: "quantity_exponent", request: CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1e2"}}}, want: ErrInvalidQuantitySyntax},
	}
	for _, companyID := range []int64{0, -1} {
		id := companyID
		tests = append(tests, struct {
			name    string
			request CheckoutRequest
			want    error
		}{name: "invalid_company", request: CheckoutRequest{IdempotencyKey: "key", CompanyID: &id, Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1"}}}, want: ErrInvalidCheckoutCompany})
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := ValidateCheckoutRequest(test.request)
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
			if test.want == nil && len(parsed.Items) != len(test.request.Items) {
				t.Fatalf("résultat incomplet: %+v", parsed)
			}
		})
	}
}

func TestValidateCheckoutRequestCopiesAndCanonicalizes(t *testing.T) {
	companyID := int64(9)
	request := CheckoutRequest{IdempotencyKey: "stable-key", CompanyID: &companyID, Items: []CheckoutItemRequest{
		{ProductID: 5, Quantity: "2.50"},
		{ProductID: 2, Quantity: "1.000"},
	}}
	originalItems := append([]CheckoutItemRequest(nil), request.Items...)

	parsed, err := ValidateCheckoutRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(request.Items, originalItems) || companyID != 9 || request.CompanyID != &companyID {
		t.Fatalf("requête modifiée: %+v company=%d", request, companyID)
	}
	if parsed.CompanyID == request.CompanyID || parsed.CompanyID == nil || *parsed.CompanyID != 9 {
		t.Fatal("CompanyID interne non copié")
	}
	if len(parsed.Items) != 2 || parsed.Items[0].ProductID != 2 || parsed.Items[1].ProductID != 5 ||
		parsed.Items[0].Quantity.PostgreSQLString() != "1.000" || parsed.Items[1].Quantity.PostgreSQLString() != "2.500" {
		t.Fatalf("ordre ou quantités canoniques incorrects: %+v", parsed.Items)
	}
}

func TestValidateCheckoutIdentity(t *testing.T) {
	for _, test := range []struct {
		id   int64
		want error
	}{{id: -1, want: ErrInvalidCheckoutIdentity}, {id: 0, want: ErrInvalidCheckoutIdentity}, {id: 1}} {
		err := ValidateCheckoutIdentity(CheckoutIdentity{UserID: test.id, Role: "UNTRUSTED", CustomerType: "UNTRUSTED"})
		if !errors.Is(err, test.want) {
			t.Fatalf("UserID=%d: erreur=%v, attendue=%v", test.id, err, test.want)
		}
	}
}

func TestStockMilliUnitsCovers(t *testing.T) {
	quantity := mustCheckoutQuantity(t, "4.000")
	for _, test := range []struct {
		stock StockMilliUnits
		want  bool
	}{{stock: -1}, {stock: 0}, {stock: 3999}, {stock: 4000, want: true}, {stock: 4001, want: true}, {stock: StockMilliUnits(math.MaxInt64), want: true}} {
		if got := test.stock.Covers(quantity); got != test.want {
			t.Fatalf("stock=%d: Covers=%v, attendu=%v", test.stock, got, test.want)
		}
	}
	if StockMilliUnits(math.MaxInt64).Covers(Quantity{}) {
		t.Fatal("Quantity invalide artificielle couverte")
	}
}

func TestCentsAtLeastInt64(t *testing.T) {
	for _, test := range []struct {
		amount  int64
		minimum int64
		want    bool
	}{{3999, 4000, false}, {4000, 4000, true}, {4001, 4000, true}, {0, 0, true}, {0, -1, true}, {math.MaxInt64, 4000, true}} {
		amount, err := newCents(big.NewInt(test.amount))
		if err != nil {
			t.Fatal(err)
		}
		if got := amount.AtLeastInt64(test.minimum); got != test.want {
			t.Fatalf("%d >= %d: %v, attendu=%v", test.amount, test.minimum, got, test.want)
		}
		if amount.PostgreSQLString() != big.NewInt(test.amount).String() {
			t.Fatal("la comparaison a muté le big.Int du montant")
		}
	}
}

func checkoutRequestForValidation() CheckoutRequest {
	return CheckoutRequest{IdempotencyKey: "key", Items: []CheckoutItemRequest{{ProductID: 1, Quantity: "1.250"}}}
}
