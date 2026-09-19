package orders

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrIdempotencyKeyConflict signifie uniquement que l'INSERT a perdu la course
// sur (customer_user_id, idempotency_key). Le hash doit être relu après rollback.
var ErrIdempotencyKeyConflict = errors.New("order idempotency key conflict")

const orderReturningColumns = `
    id, order_number, customer_user_id, company_id, created_by_user_id,
    status::text, payment_mode::text, payment_status::text,
    planned_delivery_date, customer_number, customer_name, customer_email,
    customer_phone, delivery_address, delivery_postal_code, delivery_locality,
    delivery_country, created_at, updated_at, idempotency_key,
    idempotency_request_hash, total_ht_exact_cents::text,
    total_ht_cents::text, total_vat_cents::text, cash_rounding_cents,
    total_ttc_cents::text, total_ttc_rounding_policy, customer_type::text`

const insertOrderSQL = `INSERT INTO orders (
    order_number, customer_user_id, company_id, created_by_user_id,
    status, payment_mode, payment_status, planned_delivery_date,
    customer_number, customer_name, customer_email, customer_phone,
    delivery_address, delivery_postal_code, delivery_locality, delivery_country,
    idempotency_key, idempotency_request_hash,
    total_ht_exact_cents, total_ht_cents, total_vat_cents, cash_rounding_cents,
    total_ttc_cents, total_ttc_rounding_policy, customer_type
) VALUES (
    $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,
    $19::numeric,$20::numeric,$21::numeric,$22,$23::numeric,$24,$25
) RETURNING` + orderReturningColumns + `;`

// InsertOrder persiste fidèlement un record déjà validé. Il ne relit aucune
// donnée métier et ne recalcule aucun montant ou snapshot.
func (store *TransactionStore) InsertOrder(ctx context.Context, record CreateOrderRecord) (Order, error) {
	if record.Customer.CustomerType != OrderCustomerTypeIndividual && record.Customer.CustomerType != OrderCustomerTypeCompany {
		return Order{}, newOrderRepositoryFailure("insert order customer type", errors.New("invalid customer type"))
	}
	order, err := scanOrder(store.db.QueryRow(ctx, insertOrderSQL,
		record.OrderNumber,
		record.Customer.CustomerUserID,
		record.Customer.CompanyID,
		record.Customer.CreatedByUserID,
		record.Status,
		record.Customer.PaymentMode,
		record.PaymentStatus,
		record.PlannedDeliveryDate,
		record.Customer.CustomerNumber,
		record.Customer.CustomerName,
		record.Customer.CustomerEmail,
		record.Customer.CustomerPhone,
		record.Customer.DeliveryAddress,
		record.Customer.DeliveryPostalCode,
		record.Customer.DeliveryLocality,
		record.Customer.DeliveryCountry,
		record.IdempotencyKey,
		record.IdempotencyRequestHash[:],
		record.TotalHTExact.PostgreSQLString(),
		record.TotalHT.PostgreSQLString(),
		record.TotalVAT.PostgreSQLString(),
		int16(record.CashRounding),
		record.TotalTTC.PostgreSQLString(),
		record.TTCRoundingPolicy,
		record.Customer.CustomerType,
	))
	if err != nil {
		return Order{}, mapOrderWriteError("insert order", err)
	}
	return order, nil
}

const orderItemReturningColumns = `
    id, order_id, product_id, product_reference, product_name, product_detail,
    quantity::text, unit_price_cents, line_total_cents::text, created_at,
    product_origin, product_unit::text, vat_rate::text, line_ht_exact_cents::text,
    pricing_model::text, package_weight_kg::text`

const insertOrderItemSQL = `INSERT INTO order_items (
    order_id, product_id, product_reference, product_name, product_detail,
    quantity, unit_price_cents, line_total_cents,
    product_origin, product_unit, vat_rate, line_ht_exact_cents,
    pricing_model, package_weight_kg
) VALUES ($1,$2,$3,$4,$5,$6::numeric,$7,$8::numeric,$9,$10,$11::numeric,$12::numeric,$13,$14::numeric)
RETURNING` + orderItemReturningColumns + `;`

// InsertOrderItems copie puis trie les records par Product ID. Les triggers 047
// créent les gardes PENDING ; aucune écriture manuelle de garde n'est effectuée.
func (store *TransactionStore) InsertOrderItems(
	ctx context.Context,
	orderID int64,
	records []CreateOrderItemRecord,
) ([]OrderItem, error) {
	ordered := append([]CreateOrderItemRecord(nil), records...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ProductID < ordered[j].ProductID })
	items := make([]OrderItem, 0, len(ordered))
	for _, record := range ordered {
		pricingModel := record.PricingModel
		if pricingModel == "" {
			pricingModel = LinePricingModelLegacy
		}
		item, err := scanOrderItem(store.db.QueryRow(ctx, insertOrderItemSQL,
			orderID,
			record.ProductID,
			record.ProductReference,
			record.ProductName,
			record.ProductDetail,
			record.Quantity.PostgreSQLString(),
			int32(record.UnitPrice),
			record.LineTotal.PostgreSQLString(),
			record.ProductOrigin,
			record.ProductUnit,
			record.VATRate.PostgreSQLString(),
			record.LineHTExact.PostgreSQLString(),
			pricingModel,
			record.PackageWeightKG,
		))
		if err != nil {
			return nil, mapOrderWriteError("insert order item", err)
		}
		items = append(items, item)
	}
	return items, nil
}

const insertCreatedEventSQL = `INSERT INTO order_events (
    order_id, event_type, created_by_user_id
) VALUES ($1,$2,$3)
RETURNING id, order_id, event_type::text, created_by_user_id, created_at;`

func (store *TransactionStore) InsertCreatedEvent(
	ctx context.Context,
	orderID int64,
	actorID int64,
) (OrderEvent, error) {
	var event OrderEvent
	var eventType string
	err := store.db.QueryRow(ctx, insertCreatedEventSQL, orderID, OrderEventCreated, actorID).Scan(
		&event.ID, &event.OrderID, &eventType, &event.CreatedByUserID, &event.CreatedAt,
	)
	if err != nil {
		return OrderEvent{}, mapOrderWriteError("insert created event", err)
	}
	event.EventType = OrderEventType(eventType)
	return event, nil
}

func scanOrder(row pgx.Row) (Order, error) {
	var order Order
	var status, paymentMode, paymentStatus string
	var hash []byte
	var totalHTExact, totalHT, totalVAT, totalTTC, ttcPolicy string
	var cashRounding int16
	var customerType *string
	err := row.Scan(
		&order.ID, &order.OrderNumber, &order.CustomerUserID, &order.CompanyID,
		&order.CreatedByUserID, &status, &paymentMode, &paymentStatus,
		&order.PlannedDeliveryDate, &order.CustomerNumber, &order.CustomerName,
		&order.CustomerEmail, &order.CustomerPhone, &order.DeliveryAddress,
		&order.DeliveryPostalCode, &order.DeliveryLocality, &order.DeliveryCountry,
		&order.CreatedAt, &order.UpdatedAt, &order.IdempotencyKey, &hash,
		&totalHTExact, &totalHT, &totalVAT, &cashRounding, &totalTTC, &ttcPolicy, &customerType,
	)
	if err != nil {
		return Order{}, err
	}
	if customerType != nil {
		value := OrderCustomerType(*customerType)
		if value != OrderCustomerTypeIndividual && value != OrderCustomerTypeCompany {
			return Order{}, errors.New("invalid persisted order customer type")
		}
		order.CustomerType = &value
	}
	if hash == nil {
		order.IdempotencyRequestHash = OptionalIdempotencyHash{}
	} else if len(hash) != sha256Size {
		return Order{}, errInvalidStoredIdempotencyHash
	} else {
		var copiedHash [sha256Size]byte
		copy(copiedHash[:], hash)
		order.IdempotencyRequestHash = NewOptionalIdempotencyHash(copiedHash)
	}
	order.Status = OrderStatus(status)
	order.PaymentMode = PaymentMode(paymentMode)
	order.PaymentStatus = PaymentStatus(paymentStatus)
	if order.TotalHTExact, err = parsePersistedExactAmount(totalHTExact, maxTotalMilliCents); err != nil {
		return Order{}, err
	}
	if order.TotalHT, err = parsePersistedCents(totalHT); err != nil {
		return Order{}, err
	}
	if order.TotalVAT, err = parsePersistedCents(totalVAT); err != nil {
		return Order{}, err
	}
	if order.CashRounding, err = newCashRoundingCents(int64(cashRounding)); err != nil {
		return Order{}, err
	}
	if order.TotalTTC, err = parsePersistedCents(totalTTC); err != nil {
		return Order{}, err
	}
	order.TTCRoundingPolicy = TTCRoundingPolicy(ttcPolicy)
	if order.TTCRoundingPolicy != TTCRoundingPolicyCent && order.TTCRoundingPolicy != TTCRoundingPolicyCash005 {
		return Order{}, ErrInvalidCashRounding
	}
	return order, nil
}

func scanOrderItem(row pgx.Row) (OrderItem, error) {
	var item OrderItem
	var quantity, lineTotal, vatRate, lineHTExact, pricingModel string
	var unitPrice int32
	err := row.Scan(
		&item.ID, &item.OrderID, &item.ProductID, &item.ProductReference,
		&item.ProductName, &item.ProductDetail, &quantity, &unitPrice,
		&lineTotal, &item.CreatedAt, &item.ProductOrigin, &item.ProductUnit,
		&vatRate, &lineHTExact, &pricingModel, &item.PackageWeightKG,
	)
	if err != nil {
		return OrderItem{}, err
	}
	if item.Quantity, err = ParseQuantity(quantity); err != nil {
		return OrderItem{}, err
	}
	item.UnitPrice = UnitPriceCents(unitPrice)
	if item.LineTotal, err = parsePersistedCents(lineTotal); err != nil {
		return OrderItem{}, err
	}
	if item.VATRate, err = ParseVATRate(vatRate); err != nil {
		return OrderItem{}, err
	}
	if item.LineHTExact, err = parsePersistedExactAmount(lineHTExact, maxLineMilliCents); err != nil {
		return OrderItem{}, err
	}
	item.PricingModel = LinePricingModel(pricingModel)
	if item.PricingModel != LinePricingModelLegacy && item.PricingModel != LinePricingModelPackageV2 {
		return OrderItem{}, errors.New("invalid persisted line pricing model")
	}
	return item, nil
}

func parsePersistedExactAmount(value string, maximum *big.Int) (ExactAmount, error) {
	parsed, err := parsePersistedUnsignedDecimal(value, 3)
	if err != nil {
		return ExactAmount{}, err
	}
	return newExactAmount(parsed, maximum)
}

func parsePersistedCents(value string) (Cents, error) {
	parsed, err := parsePersistedUnsignedDecimal(value, 0)
	if err != nil {
		return Cents{}, err
	}
	return newCents(parsed)
}

func parsePersistedUnsignedDecimal(value string, scale int) (*big.Int, error) {
	if !isUnsignedDecimal(value, scale) {
		return nil, errors.New("invalid persisted decimal")
	}
	parts := strings.Split(value, ".")
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	fraction += strings.Repeat("0", scale-len(fraction))
	integer, ok := new(big.Int).SetString(parts[0]+fraction, 10)
	if !ok {
		return nil, errors.New("invalid persisted decimal")
	}
	return integer, nil
}

func mapOrderWriteError(operation string, cause error) error {
	switch {
	case isOrderConstraint(cause, "23505", "uq_orders_customer_idempotency_key"):
		return orderRepositorySemanticError(operation, ErrIdempotencyKeyConflict, cause)
	case IsOrderNumberConflict(cause):
		return orderRepositorySemanticError(operation, ErrOrderNumberConflict, cause)
	case isOrderConstraint(cause, "23503", "fk_order_item_product"):
		return orderRepositorySemanticError(operation, ErrProductNotFound, cause)
	default:
		return newOrderRepositoryFailure(operation, cause)
	}
}

func isOrderConstraint(err error, code, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == name
}

type orderRepositoryFailure struct {
	operation string
	cause     error
}

func (failure orderRepositoryFailure) Error() string {
	return fmt.Sprintf("orders repository: %s failed", failure.operation)
}

func (failure orderRepositoryFailure) Unwrap() error { return failure.cause }

func newOrderRepositoryFailure(operation string, cause error) error {
	return orderRepositoryFailure{operation: operation, cause: cause}
}

type orderRepositorySemanticFailure struct {
	kind  error
	cause error
}

func (failure orderRepositorySemanticFailure) Error() string { return failure.kind.Error() }
func (failure orderRepositorySemanticFailure) Unwrap() []error {
	return []error{failure.kind, failure.cause}
}

func orderRepositorySemanticError(operation string, kind, cause error) error {
	return fmt.Errorf("orders repository: %s: %w", operation, orderRepositorySemanticFailure{kind: kind, cause: cause})
}
