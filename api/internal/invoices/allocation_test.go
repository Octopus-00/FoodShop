package invoices

import (
	"fmt"
	"testing"
)

func TestAllocateCashRoundingDeterministically(t *testing.T) {
	source := Source{TotalHTCents: "5", Items: []SourceItem{
		{ID: "20", VATRate: "8.10", LineHTExactCents: "1.400"},
		{ID: "10", VATRate: "8.10", LineHTExactCents: "1.400"},
	}, VAT: []SourceVAT{{Rate: "8.10", VATCents: "1"}}}
	result, err := allocate(source)
	if err != nil {
		t.Fatal(err)
	}
	// Les restes HT sont égaux : l'identifiant 10 gagne le centime. La TVA
	// suit la même règle, ce qui rend la ventilation reproductible.
	if result[0].HT != "2" || result[1].HT != "3" || result[0].VAT != "0" || result[1].VAT != "1" ||
		result[0].TTC != "2" || result[1].TTC != "4" {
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
	source := Source{TotalHTCents: "5", Items: []SourceItem{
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
	if ht != 5 || vat != 1 || ttc != 6 {
		t.Fatalf("sommes HT=%d TVA=%d TTC=%d", ht, vat, ttc)
	}
}

func TestAllocateDistributesEveryCashRoundingDeltaWithoutNegativeLines(t *testing.T) {
	for _, test := range []struct {
		name   string
		exacts []string
		want   string
		delta  int64
	}{
		{"minus_two", []string{"6.000", "6.000"}, "10", -2},
		{"minus_one", []string{"3.000", "3.000"}, "5", -1},
		{"zero", []string{"2.000", "3.000"}, "5", 0},
		{"plus_one", []string{"2.000", "2.000"}, "5", 1},
		{"plus_two", []string{"1.000", "2.000"}, "5", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			items := make([]SourceItem, len(test.exacts))
			var roundedSum int64
			for index, exact := range test.exacts {
				items[index] = SourceItem{ID: fmt.Sprint(index + 1), VATRate: "0.00", LineHTExactCents: exact}
				var cents int64
				_, _ = fmt.Sscan(exact, &cents)
				roundedSum += cents
			}
			source := Source{TotalHTCents: test.want, Items: items,
				VAT: []SourceVAT{{Rate: "0.00", VATCents: "0"}}}
			first, err := allocate(source)
			if err != nil {
				t.Fatal(err)
			}
			second, err := allocate(source)
			if err != nil || fmt.Sprint(first) != fmt.Sprint(second) {
				t.Fatalf("allocation non déterministe: first=%v second=%v err=%v", first, second, err)
			}
			var total int64
			for _, line := range first {
				var value int64
				if _, err := fmt.Sscan(line.HT, &value); err != nil || value < 0 {
					t.Fatalf("ligne invalide: %+v err=%v", line, err)
				}
				total += value
			}
			var target int64
			_, _ = fmt.Sscan(test.want, &target)
			if total != target || target-roundedSum != test.delta {
				t.Fatalf("total=%d cible=%d delta=%d attendu=%d", total, target, target-roundedSum, test.delta)
			}
		})
	}
}
