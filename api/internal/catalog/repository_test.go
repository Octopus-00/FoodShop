package catalog

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"foodshop/api/internal/catalogaudience"
)

func TestBuildProductWhereSpecializesAllFilterForms(t *testing.T) {
	categoryID, subcategoryID := int64(7), int64(9)
	search := `special%_\' arbitrary`
	searchSQL := `(LOWER(p.reference) LIKE LOWER($%d) || '%%' ESCAPE '\'
      OR LOWER(p.name) LIKE '%%' || LOWER($%d) || '%%' ESCAPE '\'
      OR LOWER(COALESCE(p.detail, '')) LIKE '%%' || LOWER($%d) || '%%' ESCAPE '\'
      OR LOWER(COALESCE(p.origin, '')) LIKE '%%' || LOWER($%d) || '%%' ESCAPE '\')`
	tests := []struct {
		name   string
		filter ProductFilter
		want   string
		args   []any
	}{
		{"none", ProductFilter{}, visibleProductBaseWhere, []any{catalogaudience.Individual}},
		{"category", ProductFilter{CategoryID: &categoryID}, visibleProductBaseWhere + "\n  AND publication.category_id = $2", []any{catalogaudience.Individual, &categoryID}},
		{"subcategory", ProductFilter{SubcategoryID: &subcategoryID}, visibleProductBaseWhere + "\n  AND publication.subcategory_id = $2", []any{catalogaudience.Individual, &subcategoryID}},
		{"search", ProductFilter{Query: search}, visibleProductBaseWhere + "\n  AND " + fmt.Sprintf(searchSQL, 2, 2, 2, 2), []any{catalogaudience.Individual, escapeLikePattern(search)}},
		{"category subcategory", ProductFilter{CategoryID: &categoryID, SubcategoryID: &subcategoryID}, visibleProductBaseWhere + "\n  AND publication.category_id = $2\n  AND publication.subcategory_id = $3", []any{catalogaudience.Individual, &categoryID, &subcategoryID}},
		{"category search", ProductFilter{CategoryID: &categoryID, Query: search}, visibleProductBaseWhere + "\n  AND publication.category_id = $2\n  AND " + fmt.Sprintf(searchSQL, 3, 3, 3, 3), []any{catalogaudience.Individual, &categoryID, escapeLikePattern(search)}},
		{"subcategory search", ProductFilter{SubcategoryID: &subcategoryID, Query: search}, visibleProductBaseWhere + "\n  AND publication.subcategory_id = $2\n  AND " + fmt.Sprintf(searchSQL, 3, 3, 3, 3), []any{catalogaudience.Individual, &subcategoryID, escapeLikePattern(search)}},
		{"all", ProductFilter{CategoryID: &categoryID, SubcategoryID: &subcategoryID, Query: search}, visibleProductBaseWhere + "\n  AND publication.category_id = $2\n  AND publication.subcategory_id = $3\n  AND " + fmt.Sprintf(searchSQL, 4, 4, 4, 4), []any{catalogaudience.Individual, &categoryID, &subcategoryID, escapeLikePattern(search)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := buildProductWhere(catalogaudience.Individual, test.filter)
			if got.sql != test.want || !reflect.DeepEqual(got.args, test.args) {
				t.Fatalf("where/args mismatch\ngot SQL:\n%s\nwant SQL:\n%s\ngot args=%#v\nwant args=%#v", got.sql, test.want, got.args, test.args)
			}
			if strings.Contains(got.sql, "IS NULL OR") || strings.Contains(got.sql, "$4 = ''") || strings.Contains(got.sql, search) || strings.Contains(got.sql, escapeLikePattern(search)) {
				t.Fatalf("optional branch or user value leaked into SQL:\n%s", got.sql)
			}
		})
	}
}

func TestBuildProductWhereTreatsAbsentAndEmptySearchEqually(t *testing.T) {
	absent := buildProductWhere(catalogaudience.Company, ProductFilter{})
	empty := buildProductWhere(catalogaudience.Company, ProductFilter{Query: ""})
	if absent.sql != empty.sql || !reflect.DeepEqual(absent.args, empty.args) {
		t.Fatalf("absent=%+v empty=%+v", absent, empty)
	}
}

func TestBuildProductQueriesSharesPredicatesAndNumbersPaginationAfterFilters(t *testing.T) {
	c2 := buildProductQueries(catalogaudience.Individual, ProductFilter{Page: 1, Limit: 40}, 0)
	if c2.countSQL != countProductsBaseSQL+visibleProductBaseWhere+";" ||
		c2.listSQL != listProductsBaseSQL+visibleProductBaseWhere+"\nORDER BY LOWER(p.name) ASC, p.id ASC\nOFFSET $2 LIMIT $3;" ||
		!reflect.DeepEqual(c2.countArgs, []any{catalogaudience.Individual}) ||
		!reflect.DeepEqual(c2.listArgs, []any{catalogaudience.Individual, int64(0), 40}) ||
		strings.Contains(c2.countSQL+c2.listSQL, "AND p.active") {
		t.Fatalf("unexpected C2 queries: count=%q args=%#v list=%q args=%#v", c2.countSQL, c2.countArgs, c2.listSQL, c2.listArgs)
	}

	categoryID, subcategoryID := int64(7), int64(9)
	filter := ProductFilter{CategoryID: &categoryID, SubcategoryID: &subcategoryID, Query: "needle", Page: 3, Limit: 40}
	queries := buildProductQueries(catalogaudience.Individual, filter, 80)
	countWhere := strings.TrimSuffix(strings.TrimPrefix(queries.countSQL, countProductsBaseSQL), ";")
	listTail := strings.TrimPrefix(queries.listSQL, listProductsBaseSQL)
	listWhere, pagination, found := strings.Cut(listTail, "\nORDER BY")
	if !found || countWhere != listWhere {
		t.Fatalf("COUNT/LIST predicates diverged\nCOUNT:\n%s\nLIST:\n%s", countWhere, listWhere)
	}
	if pagination != " LOWER(p.name) ASC, p.id ASC\nOFFSET $5 LIMIT $6;" {
		t.Fatalf("pagination=%q", pagination)
	}
	if !reflect.DeepEqual(queries.countArgs, queries.listArgs[:len(queries.countArgs)]) || !reflect.DeepEqual(queries.listArgs[len(queries.countArgs):], []any{int64(80), 40}) {
		t.Fatalf("count args=%#v list args=%#v", queries.countArgs, queries.listArgs)
	}
}

func TestListProductsProjectsImagePresenceWithoutAnAdditionalQuery(t *testing.T) {
	if strings.Count(listProductsBaseSQL, "p.image_path") != 1 || strings.Contains(listProductsBaseSQL, "p.image_path IS NOT NULL") {
		t.Fatalf("image path must be projected once by the existing list query:\n%s", listProductsBaseSQL)
	}
}

func TestListCategoriesLocalizesOnlyTaxonomyProjection(t *testing.T) {
	for _, fragment := range []string{
		"COALESCE(ct.name, c.name)", "c.icon_key", "COALESCE(sct.name, sc.name)",
		"ct.language = $2", "sct.language = $2", "c.customer_type = $1",
		"c.display_order ASC", "sc.display_order ASC",
	} {
		if !strings.Contains(listCategoriesSQL, fragment) {
			t.Fatalf("localized Category SQL missing %q:\n%s", fragment, listCategoriesSQL)
		}
	}
	if strings.Contains(countProductsBaseSQL+listProductsBaseSQL, "category_translations") ||
		strings.Contains(countProductsBaseSQL+listProductsBaseSQL, "subcategory_translations") {
		t.Fatal("Product search SQL must not use taxonomy translations")
	}
}

func TestEscapeLikePattern(t *testing.T) {
	tests := map[string]string{
		"plain": `plain`,
		`a%b`:   `a\%b`,
		`a_b`:   `a\_b`,
		`a\b`:   `a\\b`,
		`%_\`:   `\%\_\\`,
	}
	for input, want := range tests {
		if got := escapeLikePattern(input); got != want {
			t.Fatalf("escapeLikePattern(%q)=%q, want %q", input, got, want)
		}
	}
}

func TestProductSearchSQLLikePayloadsRemainBoundLiteralData(t *testing.T) {
	payloads := []string{
		`'`, `''`, `' OR 1=1 --`, `" ; --`, `UNION SELECT`, `%`, `_`, `\`,
		`Robert'); SELECT 1;--`, `é ç İ 東京 '`, `'; SELECT 1; --`,
	}
	var referenceSQL string
	for _, payload := range payloads {
		t.Run(payload, func(t *testing.T) {
			where := buildProductWhere(catalogaudience.Individual, ProductFilter{Query: payload})
			if len(where.args) != 2 || where.args[1] != escapeLikePattern(payload) {
				t.Fatalf("payload leaked into SQL or was not bound: sql=%q args=%#v", where.sql, where.args)
			}
			if referenceSQL == "" {
				referenceSQL = where.sql
			} else if where.sql != referenceSQL {
				t.Fatalf("payload changed SQL structure:\n%s", where.sql)
			}
			if strings.Count(where.sql, "$2") != 4 || !strings.Contains(where.sql, `ESCAPE '\'`) {
				t.Fatalf("search structure changed: %s", where.sql)
			}
		})
	}
}

func TestProductOffset(t *testing.T) {
	tests := []struct {
		page, limit int
		want        int64
		invalid     bool
	}{
		{1, 40, 0, false},
		{2, 40, 40, false},
		{10, 100, 900, false},
		{0, 40, 0, true},
		{1, 0, 0, true},
		{1, 101, 0, true},
	}
	if int(^uint(0)>>1) == math.MaxInt64 {
		tests = append(tests, struct {
			page, limit int
			want        int64
			invalid     bool
		}{math.MaxInt, 100, 0, true})
	}
	for _, test := range tests {
		got, err := productOffset(test.page, test.limit)
		if test.invalid {
			if !errors.Is(err, ErrInvalidProductFilter) {
				t.Fatalf("productOffset(%d,%d) error=%v", test.page, test.limit, err)
			}
			continue
		}
		if err != nil || got != test.want {
			t.Fatalf("productOffset(%d,%d)=(%d,%v), want %d", test.page, test.limit, got, err, test.want)
		}
	}
}
