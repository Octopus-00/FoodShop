package promotions

import "testing"

func TestPromotionSearchEscapesSQLLikePayloadsAsLiteralData(t *testing.T) {
	tests := map[string]string{
		`'`: `'`, `' OR 1=1 --`: `' OR 1=1 --`, `UNION SELECT`: `UNION SELECT`,
		`%`: `\%`, `_`: `\_`, `\`: `\\`, `Robert'); SELECT 1;--`: `Robert'); SELECT 1;--`,
		`é ç İ 東京 '`: `é ç İ 東京 '`,
	}
	for input, want := range tests {
		if got := escapePromotionLike(input); got != want {
			t.Fatalf("escapePromotionLike(%q)=%q, want %q", input, got, want)
		}
	}
	if adminPromotionWhere == "" || listAdminPromotionsSQL == "" {
		t.Fatal("fixed promotion query unexpectedly empty")
	}
}
