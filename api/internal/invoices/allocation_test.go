package invoices

import (
	"fmt"
	"testing"
)

func TestAllocateLargestRemaindersDeterministically(t *testing.T) {
	source := Source{TotalHTCents: "3", Items: []SourceItem{
		{ID: "20", VATRate: "8.10", LineHTExactCents: "1.400"},
		{ID: "10", VATRate: "8.10", LineHTExactCents: "1.400"},
	}, VAT: []SourceVAT{{Rate: "8.10", VATCents: "1"}}}
	result, err := allocate(source)
	if err != nil {
		t.Fatal(err)
	}
	// Les restes HT sont égaux : l'identifiant 10 gagne le centime. La TVA
	// suit la même règle, ce qui rend la ventilation reproductible.
	if result[0].HT != "1" || result[1].HT != "2" || result[0].VAT != "0" || result[1].VAT != "1" ||
		result[0].TTC != "1" || result[1].TTC != "3" {
		t.Fatalf("allocation=%+v", result)
	}
}

func TestAllocateRejectsIncoherentTargets(t *testing.T) {
	_, err := allocate(Source{TotalHTCents: "9", Items: []SourceItem{{ID: "1", VATRate: "8.10", LineHTExactCents: "1.000"}}, VAT: []SourceVAT{{Rate: "8.10", VATCents: "0"}}})
	if err == nil {
		t.Fatal("total incohérent accepté")
	}
}

func TestAllocateKeepsMultipleVATGroupsAndInvoiceTotalsExact(t *testing.T) {
	source := Source{TotalHTCents: "4", Items: []SourceItem{
		{ID: "1", VATRate: "2.60", LineHTExactCents: "1.200"},
		{ID: "2", VATRate: "8.10", LineHTExactCents: "1.200"},
		{ID: "3", VATRate: "8.10", LineHTExactCents: "1.200"},
	}, VAT: []SourceVAT{{Rate: "2.60", VATCents: "0"}, {Rate: "8.10", VATCents: "1"}}}
	result, err := allocate(source)
	if err != nil {
		t.Fatal(err)
	}
	ht, vat, ttc := 0, 0, 0
	for _, line := range result {
		var lineHT, lineVAT, lineTTC int
		_, _ = fmt.Sscan(line.HT, &lineHT)
		_, _ = fmt.Sscan(line.VAT, &lineVAT)
		_, _ = fmt.Sscan(line.TTC, &lineTTC)
		ht, vat, ttc = ht+lineHT, vat+lineVAT, ttc+lineTTC
	}
	if ht != 4 || vat != 1 || ttc != 5 {
		t.Fatalf("sommes HT=%d TVA=%d TTC=%d", ht, vat, ttc)
	}
}
