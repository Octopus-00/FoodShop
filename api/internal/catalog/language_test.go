package catalog

import "testing"

func TestParseLanguage(t *testing.T) {
	for _, value := range []string{"fr", "de", "it", "en"} {
		language, ok := ParseLanguage(value)
		if !ok || string(language) != value {
			t.Fatalf("ParseLanguage(%q)=(%q,%v)", value, language, ok)
		}
	}
	for _, value := range []string{"", "es", "de-CH", "FR", " fr"} {
		if language, ok := ParseLanguage(value); ok || language != "" {
			t.Fatalf("ParseLanguage(%q)=(%q,%v), want invalid", value, language, ok)
		}
	}
}
