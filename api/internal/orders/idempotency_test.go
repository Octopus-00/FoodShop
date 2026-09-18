package orders

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func TestCanonicalCheckoutHashIsDeterministic(t *testing.T) {
	one := mustCheckoutQuantity(t, "1")
	two := mustCheckoutQuantity(t, "2.500")
	forward := []CheckoutItemIdentity{{ProductID: 7, Quantity: one}, {ProductID: 2, Quantity: two}}
	reverse := []CheckoutItemIdentity{{ProductID: 2, Quantity: two}, {ProductID: 7, Quantity: one}}
	first, err := CanonicalCheckoutHash(nil, forward)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CanonicalCheckoutHash(nil, reverse)
	if err != nil || first != second {
		t.Fatalf("hash dépendant de l'ordre: %x / %x, err=%v", first, second, err)
	}
	if !reflect.DeepEqual(forward, []CheckoutItemIdentity{{ProductID: 7, Quantity: one}, {ProductID: 2, Quantity: two}}) {
		t.Fatal("la canonicalisation a modifié les Items appelants")
	}
}

func TestCanonicalCheckoutHashDistinguishesControlledInputs(t *testing.T) {
	one := mustCheckoutQuantity(t, "1")
	two := mustCheckoutQuantity(t, "2")
	companyA, companyB := int64(10), int64(11)
	base, _ := CanonicalCheckoutHash(nil, []CheckoutItemIdentity{{ProductID: 1, Quantity: one}})
	differentQuantity, _ := CanonicalCheckoutHash(nil, []CheckoutItemIdentity{{ProductID: 1, Quantity: two}})
	differentProduct, _ := CanonicalCheckoutHash(nil, []CheckoutItemIdentity{{ProductID: 2, Quantity: one}})
	forCompanyA, _ := CanonicalCheckoutHash(&companyA, []CheckoutItemIdentity{{ProductID: 1, Quantity: one}})
	forCompanyB, _ := CanonicalCheckoutHash(&companyB, []CheckoutItemIdentity{{ProductID: 1, Quantity: one}})
	for _, other := range [][32]byte{differentQuantity, differentProduct, forCompanyA, forCompanyB} {
		if base == other {
			t.Fatal("deux requêtes distinctes ont le même encodage canonique")
		}
	}
	if forCompanyA == forCompanyB {
		t.Fatal("company_id absent du hash Employee")
	}
}

func TestCanonicalCheckoutHashUsesCanonicalQuantity(t *testing.T) {
	var hashes [][32]byte
	for _, text := range []string{"1", "1.0", "1.000"} {
		hash, err := CanonicalCheckoutHash(nil, []CheckoutItemIdentity{{ProductID: 4, Quantity: mustCheckoutQuantity(t, text)}})
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, hash)
	}
	if hashes[0] != hashes[1] || hashes[1] != hashes[2] {
		t.Fatalf("quantités équivalentes: %x", hashes)
	}
}

func TestCanonicalCheckoutHashRejectsDuplicateProduct(t *testing.T) {
	quantity := mustCheckoutQuantity(t, "1")
	_, err := CanonicalCheckoutHash(nil, []CheckoutItemIdentity{{ProductID: 3, Quantity: quantity}, {ProductID: 3, Quantity: quantity}})
	if !errors.Is(err, ErrDuplicateCheckoutProduct) {
		t.Fatalf("doublon accepté: %v", err)
	}
}

func TestValidateIdempotencyKey(t *testing.T) {
	validUnicode128 := strings.Repeat("é", 128)
	if utf8.RuneCountInString(validUnicode128) != 128 {
		t.Fatal("fixture Unicode incorrecte")
	}
	tests := []struct {
		name string
		key  string
		want error
	}{
		{"valid", "checkout-20260906-1", nil},
		{"empty", "", ErrInvalidIdempotencyKey},
		{"leading space", " key", ErrInvalidIdempotencyKey},
		{"trailing space", "key ", ErrInvalidIdempotencyKey},
		{"128", strings.Repeat("a", 128), nil},
		{"128 unicode", validUnicode128, nil},
		{"129", strings.Repeat("a", 129), ErrInvalidIdempotencyKey},
		{"invalid utf8", string([]byte{0xff}), ErrInvalidIdempotencyKey},
		{"sql like data", `checkout-'--;-UNION SELECT`, nil},
		{"nul remains opaque data", "checkout-\x00", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateIdempotencyKey(test.key); !errors.Is(err, test.want) {
				t.Fatalf("erreur=%v, attendue=%v", err, test.want)
			}
		})
	}
}

func TestFindByIdempotencyKeyBindsSQLLikeKeysWithoutChangingQuery(t *testing.T) {
	payloads := []string{`'`, `--`, `;`, `UNION SELECT`, `Robert'); SELECT 1;--`, `é-東京-'--`, "nul\x00value"}
	var referenceSQL string
	for _, payload := range payloads {
		t.Run(payload, func(t *testing.T) {
			var requested [32]byte
			db := &customerDBDouble{rows: []pgx.Row{customerRow{err: pgx.ErrNoRows}}}
			result, err := (&TransactionStore{db: db}).FindByIdempotencyKey(context.Background(), 12, payload, requested)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := result.(IdempotencyAbsent); !ok {
				t.Fatalf("result=%T", result)
			}
			if len(db.queries) != 1 || !reflect.DeepEqual(db.args[0], []any{int64(12), payload}) {
				t.Fatalf("key was not opaque bound data: query=%q args=%#v", db.queries, db.args)
			}
			if referenceSQL == "" {
				referenceSQL = db.queries[0]
			} else if db.queries[0] != referenceSQL {
				t.Fatalf("key changed SQL structure: %q", db.queries[0])
			}
		})
	}
}

func TestFindByIdempotencyKeyCases(t *testing.T) {
	var requested [32]byte
	requested[0] = 7
	other := append([]byte(nil), requested[:]...)
	other[0] = 8
	tests := []struct {
		name string
		row  pgx.Row
		want string
	}{
		{"absent", customerRow{err: pgx.ErrNoRows}, "absent"},
		{"match", customerRow{values: []any{int64(41), requested[:]}}, "match"},
		{"mismatch", customerRow{values: []any{int64(42), other}}, "mismatch"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := &customerDBDouble{rows: []pgx.Row{test.row}}
			result, err := (&TransactionStore{db: db}).FindByIdempotencyKey(context.Background(), 12, "key", requested)
			if err != nil {
				t.Fatal(err)
			}
			switch test.want {
			case "absent":
				if _, ok := result.(IdempotencyAbsent); !ok {
					t.Fatalf("résultat=%T", result)
				}
			case "match":
				match, ok := result.(IdempotencyMatch)
				if !ok || match.Order.ID != 41 {
					t.Fatalf("résultat=%+v", result)
				}
			case "mismatch":
				mismatch, ok := result.(IdempotencyMismatch)
				if !ok || mismatch.ExistingOrderID != 42 {
					t.Fatalf("résultat=%+v", result)
				}
			}
			if len(db.queries) != 1 || !strings.Contains(db.queries[0], "idempotency_key IS NOT NULL") || !reflect.DeepEqual(db.args[0], []any{int64(12), "key"}) {
				t.Fatalf("lookup incorrect: %q %#v", db.queries, db.args)
			}
		})
	}
}

func TestFindByIdempotencyKeyDefensiveFailures(t *testing.T) {
	private := errors.New("private idempotency database detail")
	for _, test := range []struct {
		name string
		row  pgx.Row
		want error
	}{
		{"database", customerRow{err: private}, private},
		{"null historical hash", customerRow{values: []any{int64(1), nil}}, errInvalidStoredIdempotencyHash},
		{"short hash", customerRow{values: []any{int64(1), []byte{1, 2}}}, errInvalidStoredIdempotencyHash},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := &customerDBDouble{rows: []pgx.Row{test.row}}
			_, err := (&TransactionStore{db: db}).FindByIdempotencyKey(context.Background(), 1, "key", [32]byte{})
			if !errors.Is(err, test.want) || strings.Contains(err.Error(), test.want.Error()) {
				t.Fatalf("erreur défensive incorrecte: %v", err)
			}
		})
	}
}

func mustCheckoutQuantity(t *testing.T, value string) Quantity {
	t.Helper()
	quantity, err := ParseQuantity(value)
	if err != nil {
		t.Fatal(err)
	}
	return quantity
}
