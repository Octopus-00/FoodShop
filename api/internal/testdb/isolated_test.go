package testdb

import "testing"

func TestCheckTargetRejectsActiveAndUnownedDatabases(t *testing.T) {
	owned := "foodshop_test_orders_0123456789abcdef"
	for _, test := range []struct {
		target, created string
		allowed         bool
	}{
		{"foodshop", "foodshop", false},
		{"foodshop", owned, false},
		{owned, "", false},
		{"foodshop_test_fake_0123456789abcdef", owned, false},
		{owned, owned, true},
	} {
		err := CheckTarget(test.target, test.created)
		if (err == nil) != test.allowed {
			t.Fatalf("target=%q created=%q allowed=%t err=%v", test.target, test.created, test.allowed, err)
		}
	}
}
