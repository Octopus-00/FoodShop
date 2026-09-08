package main

import (
	"strings"
	"testing"
)

func TestValidateOptIn(t *testing.T) {
	for _, test := range []struct {
		value    string
		accepted bool
	}{{"", false}, {"true", false}, {"0", false}, {"1", true}} {
		err := validateOptIn(test.value)
		if (err == nil) != test.accepted {
			t.Fatalf("value=%q error=%v", test.value, err)
		}
		if err != nil && !strings.Contains(err.Error(), allowSeedEnvironment) {
			t.Fatalf("erreur sans instruction d'opt-in: %v", err)
		}
	}
}

func TestDevelopmentCatalogHasIsolatedReferences(t *testing.T) {
	seen := make(map[string]bool)
	stockCount, promotionCount := 0, 0
	if len(developmentProducts) < 12 || len(developmentProducts) > 20 {
		t.Fatalf("products=%d", len(developmentProducts))
	}
	for _, product := range developmentProducts {
		if !strings.HasPrefix(product.reference, "DEV-CAT-") || seen[product.reference] || product.price <= 0 {
			t.Fatalf("invalid product spec: %+v", product)
		}
		seen[product.reference] = true
		if product.stock >= 0 {
			stockCount++
		}
		if product.promotionalPrice != nil {
			promotionCount++
		}
	}
	if stockCount != 11 || promotionCount != 3 {
		t.Fatalf("stocks=%d promotions=%d", stockCount, promotionCount)
	}
}
