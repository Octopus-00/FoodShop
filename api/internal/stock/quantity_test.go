package stock

import "testing"

func TestParseQuantity(t *testing.T) {
	for _, test := range []struct{ input, canonical string }{{"0", "0.000"}, {"12", "12.000"}, {"2.5", "2.500"}, {"999999999.999", "999999999.999"}} {
		quantity, err := ParseQuantity(test.input)
		if err != nil || quantity.PostgreSQLString() != test.canonical {
			t.Fatalf("input=%q got=%q err=%v", test.input, quantity.PostgreSQLString(), err)
		}
	}
	for _, input := range []string{"", "-1", "1.2345", "1e2", "1,5", "+1", "1000000000"} {
		if _, err := ParseQuantity(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
