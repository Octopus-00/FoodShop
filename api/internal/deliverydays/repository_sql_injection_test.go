package deliverydays

import (
	"os"
	"strings"
	"testing"
)

func TestReplaceUsesBoundTypedArraysWithFixedStructure(t *testing.T) {
	source, err := os.ReadFile("repository.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, fragment := range []string{"unnest($1::smallint[],$2::boolean[])", "current.day_of_week=input.day_of_week"} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("missing fixed array SQL fragment %q", fragment)
		}
	}
}
