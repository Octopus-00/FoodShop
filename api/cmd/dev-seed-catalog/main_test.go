package main

import (
	"reflect"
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
	units := make(map[string]bool)
	stockCount, promotionCount := 0, 0
	if len(developmentProducts) < 12 || len(developmentProducts) > 20 {
		t.Fatalf("products=%d", len(developmentProducts))
	}
	for _, product := range developmentProducts {
		if !strings.HasPrefix(product.reference, "DEV-CAT-") || seen[product.reference] || product.price <= 0 {
			t.Fatalf("invalid product spec: %+v", product)
		}
		seen[product.reference] = true
		units[product.unit] = true
		_, _, _, weight := developmentMetadata(product.unit)
		if product.unit == "KG" && weight == nil {
			t.Fatalf("KG without package weight: %+v", product)
		}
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
	if !reflect.DeepEqual(units, map[string]bool{"KG": true, "PIECE": true, "BOUTEILLE": true, "COLIS": true}) {
		t.Fatalf("unexpected modern units: %#v", units)
	}
	_, contentValue, contentUnit, _ := developmentMetadata("BOUTEILLE")
	if contentValue != "1.000" || contentUnit != "L" {
		t.Fatalf("descriptive bottle content changed: value=%v unit=%v", contentValue, contentUnit)
	}
}
