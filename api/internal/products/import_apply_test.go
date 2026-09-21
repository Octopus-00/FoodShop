package products

import (
	"strings"
	"testing"
)

func TestProductImportLockOrderAndDeduplication(t *testing.T) {
	ids := sortedUniqueProductImportIDs([]ProductImportProduct{{ID: 9}, {ID: 2}, {ID: 9}, {ID: 4}})
	if len(ids) != 3 || ids[0] != 2 || ids[1] != 4 || ids[2] != 9 {
		t.Fatalf("ordre Product non déterministe: %v", ids)
	}
	if !strings.Contains(lockImportProductsSQL, "ORDER BY id ASC") || !strings.Contains(lockImportProductsSQL, "FOR UPDATE") {
		t.Fatal("verrou Product non ordonné")
	}
	individual := strings.Index(lockImportPublicationsSQL, "'INDIVIDUAL' THEN 0")
	company := strings.Index(lockImportPublicationsSQL, "'COMPANY' THEN 1")
	if individual < 0 || company <= individual || !strings.Contains(lockImportPublicationsSQL, "ORDER BY product_id ASC") || !strings.Contains(lockImportPublicationsSQL, "FOR UPDATE") {
		t.Fatal("verrou Publication non déterministe")
	}
}
