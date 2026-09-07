package invoices

import (
	"bytes"
	"regexp"
	"testing"
)

func TestNumberGeneratorUsesAllowedAlphabet(t *testing.T) {
	generator := NewNumberGeneratorWithReader(bytes.NewReader([]byte{0, 1, 2, 33, 34, 35}))
	suffix, err := generator.Suffix()
	if err != nil || !regexp.MustCompile(`^[A-Z0-9]{6}$`).MatchString(suffix) || suffix != "ABC789" {
		t.Fatalf("suffix=%q err=%v", suffix, err)
	}
}

func TestNumberGeneratorRejectsModuloBiasBytes(t *testing.T) {
	// 252 est rejeté ; l'octet suivant produit A.
	generator := NewNumberGeneratorWithReader(bytes.NewReader([]byte{252, 0, 0, 0, 0, 0, 0}))
	suffix, err := generator.Suffix()
	if err != nil || suffix != "AAAAAA" {
		t.Fatalf("suffix=%q err=%v", suffix, err)
	}
}
