package stock

import "context"

// ActiveCriticalPredicateSQL est l'unique définition partagée par le Dashboard
// et la liste Stock. Les alias p (products) et s (stocks) sont conventionnels.
const ActiveCriticalPredicateSQL = `p.active=TRUE AND (s.product_id IS NULL OR s.quantity <= p.minimum_stock)`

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
