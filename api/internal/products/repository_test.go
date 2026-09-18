package products

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestReplaceImageRejectsInvalidKeyBeforeDatabase(t *testing.T) {
	for _, key := range []string{"", " key", "key "} {
		if _, err := (&Repository{}).ReplaceImage(context.Background(), 1, key); !errors.Is(err, ErrInvalidImageKey) {
			t.Fatalf("clé invalide acceptée: %q", key)
		}
	}
}

func TestEscapeLikePattern(t *testing.T) {
	for input, want := range map[string]string{
		"ordinary": "ordinary",
		"ABC%":     `ABC\%`,
		"_":        `\_`,
		`a\b%c_d`:  `a\\b\%c\_d`,
	} {
		if got := escapeLikePattern(input); got != want {
			t.Fatalf("escapeLikePattern(%q)=%q, attendu %q", input, got, want)
		}
	}
}

func TestAdminProductSearchEscapesSQLLikePayloadsAsLiteralData(t *testing.T) {
	tests := map[string]string{
		`'`:                        `'`,
		`''`:                       `''`,
		`' OR 1=1 --`:              `' OR 1=1 --`,
		`" ; --`:                   `" ; --`,
		`UNION SELECT`:             `UNION SELECT`,
		`%`:                        `\%`,
		`_`:                        `\_`,
		`\`:                        `\\`,
		`Robert'); SELECT 1;--`:    `Robert'); SELECT 1;--`,
		`é ç İ 東京 '; SELECT 1; --`: `é ç İ 東京 '; SELECT 1; --`,
	}
	for input, want := range tests {
		if got := escapeLikePattern(input); got != want {
			t.Fatalf("escapeLikePattern(%q)=%q, want %q", input, got, want)
		}
	}
}

func TestMapWriteError(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code       string
		constraint string
		want       error
	}{
		{"reference", "23505", "products_reference_ci_uidx", ErrProductReferenceConflict},
		{"category_pair", "23503", "fk_product_category_subcategory", ErrProductCategorySubcategoryMismatch},
		{"tax", "23503", "fk_product_tax_category", ErrTaxCategoryNotFound},
		{"promotion_price", "23514", "chk_product_promotion_below_product_price", ErrProductPricePromotionConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cause := &pgconn.PgError{Code: tc.code, ConstraintName: tc.constraint, Message: "SENSITIVE"}
			err := mapWriteError("write", cause)
			if !errors.Is(err, tc.want) || !errors.Is(err, cause) {
				t.Fatal("sentinelle ou cause PostgreSQL perdue")
			}
			if strings.Contains(err.Error(), cause.Message) {
				t.Fatal("message PostgreSQL exposé")
			}
		})
	}
}

func TestMapWriteErrorDoesNotCollapseOtherConstraints(t *testing.T) {
	cause := &pgconn.PgError{Code: "23514", ConstraintName: "chk_product_price", Message: "SENSITIVE"}
	err := mapWriteError("write", cause)
	if errors.Is(err, ErrProductReferenceConflict) ||
		errors.Is(err, ErrProductCategorySubcategoryMismatch) ||
		errors.Is(err, ErrTaxCategoryNotFound) || errors.Is(err, ErrProductPricePromotionConflict) || !errors.Is(err, cause) {
		t.Fatal("contrainte technique reclassée ou cause perdue")
	}
	if strings.Contains(err.Error(), cause.Message) {
		t.Fatal("message PostgreSQL exposé")
	}
}
