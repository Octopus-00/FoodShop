package stock

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// VisibleProductPredicateSQL est la visibilité Catalogue autoritaire utilisée
// par Stock. EXISTS évite de compter deux fois un Product publié pour plusieurs
// audiences. Les alias p (products) et s (stocks) sont conventionnels.
const VisibleProductPredicateSQL = `EXISTS (
 SELECT 1 FROM catalog_product_publications publication
 JOIN categories category ON category.id=publication.category_id AND category.customer_type=publication.customer_type
 JOIN subcategories subcategory ON subcategory.id=publication.subcategory_id AND subcategory.customer_type=publication.customer_type
 WHERE publication.product_id=p.id
   AND publication.active=TRUE
   AND category.active=TRUE
   AND subcategory.active=TRUE
)`

// CriticalPredicateSQL est l'unique définition partagée par le Dashboard et
// la page Stock : visibilité réelle et stock absent ou inférieur/égal au seuil.
const CriticalPredicateSQL = `(` + VisibleProductPredicateSQL + `)
AND (s.product_id IS NULL OR s.quantity <= p.minimum_stock)`

type CounterDB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Item struct {
	ProductID             int64
	Reference, Name, Unit string
	Quantity              *string
	MinimumStock          string
	Critical              bool
}

type Query struct {
	Page, Limit  int
	Search       string
	CriticalOnly bool
}
type Page struct {
	Items       []Item
	Page, Limit int
	Total       int64
}
type Reader interface {
	List(context.Context, Query) (Page, error)
}

type AdjustmentCommand struct {
	AdminUserID      int64
	ProductID        int64
	Quantity         Quantity
	ExpectedQuantity *Quantity
	MovementType     string
}

type AdjustmentRepository interface {
	Adjust(context.Context, AdjustmentCommand) (Item, error)
}

type Adjuster interface {
	AdjustStock(context.Context, int64, int64, string, *string, string) (Item, error)
}
