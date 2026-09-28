package claims

import (
	"context"
	"errors"
	"fmt"
	"time"

	"foodshop/api/internal/orders"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// claimDB est la frontière SQL commune au pool et à une transaction pgx. Les
// helpers de lecture peuvent ainsi être réutilisés sans ouvrir ni valider eux-mêmes
// une transaction ; WithinTransaction reste seul propriétaire du cycle de vie.
type claimDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type claimTx interface {
	claimDB
	Commit(context.Context) error
	Rollback(context.Context) error
}

type transactionBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type PostgreSQLRepository struct {
	db    claimDB
	begin func(context.Context) (claimTx, error)
}

func NewRepository(db interface {
	claimDB
	transactionBeginner
}) *PostgreSQLRepository {
	return &PostgreSQLRepository{
		db: db,
		begin: func(ctx context.Context) (claimTx, error) {
			return db.Begin(ctx)
		},
	}
}

func (repository *PostgreSQLRepository) WithinTransaction(ctx context.Context, fn func(TransactionStore) error) error {
	tx, err := repository.begin(ctx)
	if err != nil {
		return newRepositoryFailure("begin transaction", err)
	}
	// Le rollback différé couvre chaque retour anticipé du callback. Après un
	// Commit réussi, pgx renvoie TxClosed et l'appel n'a plus d'effet utile.
	defer func() { _ = tx.Rollback(ctx) }()

	store := &postgresTransactionStore{db: tx}
	if err := fn(store); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return newRepositoryFailure("commit transaction", err)
	}
	return nil
}

type postgresTransactionStore struct{ db claimDB }

const lockAdminSQL = `SELECT id
FROM users
WHERE id=$1 AND active=TRUE AND role='ADMIN'
FOR SHARE;`

// FOR SHARE stabilise l'existence et l'état autorisé de l'Admin pendant toute
// la mutation Claims, sans prendre le verrou exclusif réservé aux lignes modifiées.
func (store *postgresTransactionStore) LockAdmin(ctx context.Context, adminUserID int64) error {
	var id int64
	if err := store.db.QueryRow(ctx, lockAdminSQL, adminUserID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAdminNotAllowed
		}
		return newRepositoryFailure("lock Admin", err)
	}
	return nil
}

const lockReplacementSQL = `SELECT replacement.id,claim.id,replacement.product_id,
replacement.product_reference,replacement.product_name,replacement.product_unit,
replacement.quantity::text,replacement.status::text,orders.company_id,
replacement.planned_delivery_date,replacement.prepared_by_admin_user_id,replacement.prepared_at,
replacement.delivered_by_admin_user_id,replacement.delivered_at
FROM replacements AS replacement
JOIN claim_outcomes AS outcome ON outcome.id=replacement.claim_outcome_id
JOIN claims AS claim ON claim.id=outcome.claim_id
JOIN orders ON orders.id=claim.order_id
WHERE replacement.id=$1
FOR UPDATE OF replacement;`

// Seule la ligne Replacement est verrouillée : son statut doit rester stable
// entre la décision métier et l'écriture, contrairement aux lignes jointes lues.
func (store *postgresTransactionStore) LockReplacement(
	ctx context.Context,
	replacementID int64,
) (LockedReplacement, error) {
	var replacement LockedReplacement
	var quantity, status string
	err := store.db.QueryRow(ctx, lockReplacementSQL, replacementID).Scan(
		&replacement.ID, &replacement.ClaimID, &replacement.ProductID,
		&replacement.ProductReference, &replacement.ProductName, &replacement.ProductUnit,
		&quantity, &status, &replacement.CompanyID, &replacement.PlannedDeliveryDate,
		&replacement.PreparedByAdminUserID, &replacement.PreparedAt,
		&replacement.DeliveredByAdminUserID, &replacement.DeliveredAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return LockedReplacement{}, ErrReplacementNotFound
	}
	if err != nil {
		return LockedReplacement{}, newRepositoryFailure("lock Replacement", err)
	}
	replacement.Status = ReplacementStatus(status)
	replacement.Quantity, err = orders.ParseQuantity(quantity)
	if err != nil {
		return LockedReplacement{}, newRepositoryFailure("parse Replacement quantity", err)
	}
	return replacement, nil
}

func (store *postgresTransactionStore) CurrentTime(ctx context.Context) (time.Time, error) {
	var current time.Time
	if err := store.db.QueryRow(ctx, `SELECT NOW();`).Scan(&current); err != nil {
		return time.Time{}, newRepositoryFailure("read current time", err)
	}
	return current, nil
}

func (store *postgresTransactionStore) LoadDeliveryConfiguration(
	ctx context.Context,
	fromDate time.Time,
) (orders.DeliveryConfiguration, error) {
	return orders.LoadDeliveryConfiguration(ctx, store.db, fromDate)
}

const consumeReplacementStockSQL = `WITH changed AS (
    UPDATE stocks
    SET quantity=quantity-$3::numeric,
        updated_at=$7
    WHERE product_id=$2
      AND quantity >= $3::numeric
    RETURNING quantity+$3::numeric AS quantity_before,quantity AS quantity_after
)
INSERT INTO stock_movements
    (product_id,movement_type,quantity,quantity_before,quantity_after,reason,created_by,
     created_at,product_reference,product_name,order_item_id,replacement_id)
SELECT $2,'REPLACEMENT',$3::numeric,quantity_before,quantity_after,
       'Préparation remplacement',$6,$7,$4,$5,NULL,$1
FROM changed;`

func (store *postgresTransactionStore) ConsumeReplacementStock(
	ctx context.Context,
	record ConsumeReplacementStockRecord,
) error {
	// Le CTE n'insère le mouvement que si le débit conditionnel a réellement
	// trouvé assez de Stock ; l'absence de ligne devient une erreur métier.
	tag, err := store.db.Exec(ctx, consumeReplacementStockSQL,
		record.ReplacementID, record.ProductID, record.Quantity.PostgreSQLString(),
		record.ProductReference, record.ProductName, record.AdminUserID, record.CreatedAt)
	if err != nil {
		return newRepositoryFailure("consume Replacement stock", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrReplacementInsufficientStock
	}
	return nil
}

const updateReplacementPreparedSQL = `UPDATE replacements
SET status='PREPARED',planned_delivery_date=$2::date,prepared_by_admin_user_id=$3,
    prepared_at=$4,updated_at=$4
WHERE id=$1 AND status='PENDING';`

func (store *postgresTransactionStore) UpdateReplacementPrepared(
	ctx context.Context,
	record PrepareReplacementRecord,
) error {
	tag, err := store.db.Exec(ctx, updateReplacementPreparedSQL,
		record.ReplacementID, record.PlannedDeliveryDate.Format("2006-01-02"),
		record.AdminUserID, record.PreparedAt)
	if err != nil {
		return newRepositoryFailure("prepare Replacement", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidReplacementTransition
	}
	return nil
}

const updateReplacementDeliveredSQL = `UPDATE replacements
SET status='DELIVERED',delivered_by_admin_user_id=$2,delivered_at=$3,updated_at=$3
WHERE id=$1 AND status='PREPARED';`

func (store *postgresTransactionStore) UpdateReplacementDelivered(
	ctx context.Context,
	record DeliverReplacementRecord,
) error {
	tag, err := store.db.Exec(ctx, updateReplacementDeliveredSQL,
		record.ReplacementID, record.AdminUserID, record.DeliveredAt)
	if err != nil {
		return newRepositoryFailure("deliver Replacement", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidReplacementTransition
	}
	return nil
}

const lockOrderSQL = `SELECT status::text,customer_user_id,company_id,
delivery_address,delivery_postal_code,delivery_locality,delivery_country
FROM orders WHERE id=$1 FOR SHARE;`

func (store *postgresTransactionStore) LockOrder(ctx context.Context, orderID int64) (LockedOrder, error) {
	var order LockedOrder
	var status string
	var customerUserID int64
	var companyID *int64
	if err := store.db.QueryRow(ctx, lockOrderSQL, orderID).Scan(&status, &customerUserID, &companyID,
		&order.DeliveryAddress, &order.DeliveryPostalCode, &order.DeliveryLocality, &order.DeliveryCountry); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LockedOrder{}, ErrOrderNotFound
		}
		return LockedOrder{}, newRepositoryFailure("lock Order", err)
	}
	order.Status = orders.OrderStatus(status)
	if companyID == nil {
		order.OwnerUserID = &customerUserID
	} else {
		order.OwnerCompanyID = companyID
	}
	return order, nil
}

func (store *postgresTransactionStore) LockCreditOwner(
	ctx context.Context,
	ownerUserID, ownerCompanyID *int64,
) error {
	if (ownerUserID == nil) == (ownerCompanyID == nil) {
		return newRepositoryFailure("lock Credit Note owner", errors.New("invalid Credit Note owner"))
	}
	query := `SELECT id FROM users WHERE id=$1 FOR UPDATE`
	identifier := ownerUserID
	if ownerCompanyID != nil {
		query = `SELECT id FROM companies WHERE id=$1 FOR UPDATE`
		identifier = ownerCompanyID
	}
	var lockedID int64
	if err := store.db.QueryRow(ctx, query, *identifier).Scan(&lockedID); err != nil {
		return newRepositoryFailure("lock Credit Note owner", err)
	}
	return nil
}

const lockOrderItemSQL = `SELECT quantity::text,product_id,product_reference,product_name,
product_unit,unit_price_cents,vat_rate::text,pricing_model::text,package_weight_kg::text
FROM order_items
WHERE order_id=$1 AND id=$2
FOR UPDATE;`

func (store *postgresTransactionStore) LockOrderItem(ctx context.Context, orderID, orderItemID int64) (LockedOrderItem, error) {
	var quantityText, vatRateText, pricingModel string
	var unitPrice int32
	var item LockedOrderItem
	if err := store.db.QueryRow(ctx, lockOrderItemSQL, orderID, orderItemID).Scan(
		&quantityText, &item.ProductID, &item.ProductReference, &item.ProductName,
		&item.ProductUnit, &unitPrice, &vatRateText, &pricingModel, &item.PackageWeightKG,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LockedOrderItem{}, ErrOrderItemNotFound
		}
		return LockedOrderItem{}, newRepositoryFailure("lock OrderItem", err)
	}
	quantity, err := orders.ParseQuantity(quantityText)
	if err != nil {
		return LockedOrderItem{}, newRepositoryFailure("parse OrderItem quantity", err)
	}
	item.Quantity = quantity
	item.UnitPrice, err = orders.NewUnitPriceCents(unitPrice)
	if err != nil {
		return LockedOrderItem{}, newRepositoryFailure("parse OrderItem unit price", err)
	}
	item.VATRate, err = orders.ParseVATRate(vatRateText)
	if err != nil {
		return LockedOrderItem{}, newRepositoryFailure("parse OrderItem VAT rate", err)
	}
	item.PricingModel = orders.LinePricingModel(pricingModel)
	return item, nil
}

const lockReplacementProductSQL = `SELECT id FROM products WHERE id=$1 FOR KEY SHARE;`

// FOR KEY SHARE empêche la disparition ou le changement de clé du Product
// référencé, tout en laissant possibles ses mises à jour non liées à cette clé.
func (store *postgresTransactionStore) LockReplacementProduct(ctx context.Context, productID int64) error {
	var id int64
	if err := store.db.QueryRow(ctx, lockReplacementProductSQL, productID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReplacementProductUnavailable
		}
		return newRepositoryFailure("lock Replacement Product", err)
	}
	return nil
}

const checkClaimCapacitySQL = `SELECT
    COALESCE(SUM(claimed_quantity) FILTER (WHERE status IN ('OPEN','ACCEPTED')),0)
        + $2::numeric <= $3::numeric
FROM claims
WHERE order_item_id=$1;`

func (store *postgresTransactionStore) CheckClaimCapacity(
	ctx context.Context,
	orderItemID int64,
	requested, ordered orders.Quantity,
) (bool, error) {
	// CreateClaim a déjà verrouillé l'OrderItem FOR UPDATE. Toutes les créations
	// visant cette même ligne recalculent donc successivement OPEN + ACCEPTED ;
	// les Claims REFUSED libèrent à nouveau leur quantité.
	var available bool
	if err := store.db.QueryRow(ctx, checkClaimCapacitySQL, orderItemID,
		requested.PostgreSQLString(), ordered.PostgreSQLString()).Scan(&available); err != nil {
		return false, newRepositoryFailure("check Claim capacity", err)
	}
	return available, nil
}

const insertClaimSQL = `INSERT INTO claims
    (order_id,order_item_id,reason,description,status,claimed_quantity,created_by_admin_user_id)
VALUES($1,$2,$3,$4,'OPEN',$5,$6)
RETURNING id,order_id,order_item_id,reason::text,description,status::text,
          claimed_quantity::text,created_by_admin_user_id,created_at,updated_at,
          resolved_at,resolved_by_admin_user_id,decision_comment;`

func (store *postgresTransactionStore) InsertClaim(ctx context.Context, record CreateClaimRecord) (Claim, error) {
	claim, err := scanClaim(store.db.QueryRow(ctx, insertClaimSQL, record.OrderID, record.OrderItemID,
		string(record.Reason), record.Description, record.ClaimedQuantity.PostgreSQLString(), record.CreatedByAdminUserID))
	if err != nil {
		return Claim{}, newRepositoryFailure("insert Claim", err)
	}
	return claim, nil
}

const insertClaimEventSQL = `INSERT INTO claim_events
    (claim_id,event_type,created_by_admin_user_id,created_at)
VALUES($1,$2,$3,$4)
RETURNING id,claim_id,event_type,created_by_admin_user_id,created_at;`

func (store *postgresTransactionStore) InsertClaimEvent(ctx context.Context, record CreateClaimEventRecord) (ClaimEvent, error) {
	var event ClaimEvent
	var eventType string
	err := store.db.QueryRow(ctx, insertClaimEventSQL, record.ClaimID, string(record.EventType),
		record.CreatedByAdminUserID, record.CreatedAt).Scan(&event.ID, &event.ClaimID, &eventType,
		&event.CreatedByAdminUserID, &event.CreatedAt)
	if err != nil {
		return ClaimEvent{}, newRepositoryFailure("insert Claim event", err)
	}
	event.EventType = ClaimEventType(eventType)
	return event, nil
}

const lockClaimSQL = `SELECT id,order_id,order_item_id,reason::text,description,status::text,
       claimed_quantity::text,created_by_admin_user_id,created_at,updated_at,
       resolved_at,resolved_by_admin_user_id,decision_comment
FROM claims
WHERE id=$1
FOR UPDATE;`

func (store *postgresTransactionStore) LockClaim(ctx context.Context, claimID int64) (Claim, error) {
	claim, err := scanClaim(store.db.QueryRow(ctx, lockClaimSQL, claimID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Claim{}, ErrClaimNotFound
	}
	if err != nil {
		return Claim{}, newRepositoryFailure("lock Claim", err)
	}
	return claim, nil
}

const lockSourceInvoiceSQL = `SELECT id
FROM invoices
WHERE order_id=$1
FOR KEY SHARE;`

func (store *postgresTransactionStore) LockSourceInvoice(ctx context.Context, orderID int64) (int64, error) {
	var invoiceID int64
	if err := store.db.QueryRow(ctx, lockSourceInvoiceSQL, orderID).Scan(&invoiceID); err != nil {
		return 0, newRepositoryFailure("lock source Invoice", err)
	}
	return invoiceID, nil
}

const loadAcceptedCreditQuantityRangeSQL = `SELECT
    CASE WHEN COUNT(*)=0 THEN NULL ELSE SUM(claim.claimed_quantity)::text END,
    (COALESCE(SUM(claim.claimed_quantity),0)+$2::numeric)::text
FROM claims AS claim
JOIN claim_outcomes AS outcome
  ON outcome.claim_id=claim.id AND outcome.outcome_type='CREDIT_NOTE'
WHERE claim.order_item_id=$1 AND claim.status='ACCEPTED';`

func (store *postgresTransactionStore) LoadAcceptedCreditQuantityRange(
	ctx context.Context,
	orderItemID int64,
	currentClaimQuantity orders.Quantity,
) (CreditQuantityRange, error) {
	var beforeText *string
	var afterText string
	if err := store.db.QueryRow(ctx, loadAcceptedCreditQuantityRangeSQL, orderItemID,
		currentClaimQuantity.PostgreSQLString()).Scan(&beforeText, &afterText); err != nil {
		return CreditQuantityRange{}, newRepositoryFailure("load accepted Credit Note quantity range", err)
	}
	var result CreditQuantityRange
	var err error
	if beforeText != nil {
		before, parseErr := orders.ParseQuantity(*beforeText)
		if parseErr != nil {
			return CreditQuantityRange{}, newRepositoryFailure("parse previous Credit Note quantity", parseErr)
		}
		result.Before = &before
	}
	result.After, err = orders.ParseQuantity(afterText)
	if err != nil {
		return CreditQuantityRange{}, newRepositoryFailure("parse cumulative Credit Note quantity", err)
	}
	return result, nil
}

const resolveClaimSQL = `UPDATE claims
SET status=$2,resolved_at=NOW(),updated_at=NOW(),resolved_by_admin_user_id=$3,decision_comment=$4
WHERE id=$1 AND status='OPEN'
RETURNING id,order_id,order_item_id,reason::text,description,status::text,
          claimed_quantity::text,created_by_admin_user_id,created_at,updated_at,
          resolved_at,resolved_by_admin_user_id,decision_comment;`

func (store *postgresTransactionStore) ResolveClaim(ctx context.Context, record ResolveClaimRecord) (Claim, error) {
	claim, err := scanClaim(store.db.QueryRow(ctx, resolveClaimSQL, record.ClaimID, string(record.Status),
		record.ResolvedByAdminUserID, record.DecisionComment))
	if errors.Is(err, pgx.ErrNoRows) {
		return Claim{}, ErrClaimAlreadyResolved
	}
	if err != nil {
		return Claim{}, newRepositoryFailure("resolve Claim", err)
	}
	return claim, nil
}

const insertClaimOutcomeSQL = `INSERT INTO claim_outcomes
    (claim_id,outcome_type,created_by_admin_user_id,created_at)
VALUES($1,$2,$3,$4)
RETURNING id,claim_id,outcome_type,created_at,created_by_admin_user_id;`

func (store *postgresTransactionStore) InsertClaimOutcome(ctx context.Context, record CreateClaimOutcomeRecord) (ClaimOutcome, error) {
	outcome, err := scanClaimOutcome(store.db.QueryRow(ctx, insertClaimOutcomeSQL, record.ClaimID,
		string(record.OutcomeType), record.CreatedByAdminUserID, record.CreatedAt))
	if err != nil {
		return ClaimOutcome{}, newRepositoryFailure("insert Claim outcome", err)
	}
	return outcome, nil
}

const insertCreditNoteSQL = `INSERT INTO credit_notes
    (claim_outcome_id,outcome_type,source_invoice_id,owner_user_id,owner_company_id,
     initial_amount_cents,remaining_amount_cents,created_by_admin_user_id,created_at)
VALUES($1,'CREDIT_NOTE',$2,$3,$4,$5,$5,$6,$7)
RETURNING id,claim_outcome_id,source_invoice_id,owner_user_id,owner_company_id,
          initial_amount_cents::text,remaining_amount_cents::text,created_by_admin_user_id,created_at;`

func (store *postgresTransactionStore) InsertCreditNote(ctx context.Context, record CreateCreditNoteRecord) (CreditNote, error) {
	creditNote, err := scanCreditNote(store.db.QueryRow(ctx, insertCreditNoteSQL,
		record.ClaimOutcomeID, record.SourceInvoiceID, record.OwnerUserID, record.OwnerCompanyID,
		record.InitialAmount.PostgreSQLString(), record.CreatedByAdminUserID, record.CreatedAt))
	if err != nil {
		return CreditNote{}, newRepositoryFailure("insert Credit Note", err)
	}
	return creditNote, nil
}

const insertReplacementSQL = `INSERT INTO replacements
    (claim_outcome_id,outcome_type,product_id,product_reference,product_name,product_unit,quantity,
     delivery_address,delivery_postal_code,delivery_locality,delivery_country,status,
     planned_delivery_date,created_by_admin_user_id,created_at,updated_at,
     prepared_by_admin_user_id,prepared_at,delivered_by_admin_user_id,delivered_at)
VALUES($1,'REPLACEMENT',$2,$3,$4,$5,$6,$7,$8,$9,$10,'PENDING',NULL,$11,$12,$12,NULL,NULL,NULL,NULL)
RETURNING id,claim_outcome_id,product_id,product_reference,product_name,product_unit,quantity::text,
          delivery_address,delivery_postal_code,delivery_locality,delivery_country,status::text,
          planned_delivery_date,created_by_admin_user_id,created_at,updated_at,
          prepared_by_admin_user_id,prepared_at,delivered_by_admin_user_id,delivered_at;`

func (store *postgresTransactionStore) InsertReplacement(ctx context.Context, record CreateReplacementRecord) (Replacement, error) {
	replacement, err := scanReplacement(store.db.QueryRow(ctx, insertReplacementSQL,
		record.ClaimOutcomeID, record.ProductID, record.ProductReference, record.ProductName,
		record.ProductUnit, record.Quantity.PostgreSQLString(), record.DeliveryAddress,
		record.DeliveryPostalCode, record.DeliveryLocality, record.DeliveryCountry,
		record.CreatedByAdminUserID, record.CreatedAt))
	if err != nil {
		return Replacement{}, newRepositoryFailure("insert Replacement", err)
	}
	return replacement, nil
}

const insertReplacementEventSQL = `INSERT INTO replacement_events
    (replacement_id,event_type,admin_user_id,created_at)
VALUES($1,$2,$3,$4)
RETURNING id,replacement_id,event_type::text,admin_user_id,created_at;`

func (store *postgresTransactionStore) InsertReplacementEvent(
	ctx context.Context,
	record CreateReplacementEventRecord,
) (ReplacementEvent, error) {
	event, err := scanReplacementEvent(store.db.QueryRow(ctx, insertReplacementEventSQL,
		record.ReplacementID, record.EventType, record.AdminUserID, record.CreatedAt))
	if err != nil {
		return ReplacementEvent{}, newRepositoryFailure("insert Replacement event", err)
	}
	return event, nil
}

func (store *postgresTransactionStore) LoadClaimDetail(ctx context.Context, claimID int64) (ClaimDetail, error) {
	return loadClaimDetail(ctx, store.db, claimID)
}

const countClaimsSQL = `SELECT COUNT(*)
FROM claims c
JOIN orders o ON o.id=c.order_id
WHERE ($1::claim_status IS NULL OR c.status=$1)
  AND ($2::bigint IS NULL OR c.order_id=$2)
  AND ($3::text IS NULL OR o.order_number=$3);`

const listClaimsSQL = `SELECT
    c.id,c.order_id,c.order_item_id,c.reason::text,c.description,c.status::text,
    c.claimed_quantity::text,c.created_by_admin_user_id,c.created_at,c.updated_at,
    c.resolved_at,c.resolved_by_admin_user_id,c.decision_comment,
    o.order_number,o.customer_user_id,o.company_id,o.created_by_user_id,
    o.customer_number,o.customer_name,o.customer_email,o.customer_phone,
    oi.product_reference,oi.product_name,oi.product_unit,oi.quantity::text
FROM claims c
JOIN orders o ON o.id=c.order_id
JOIN order_items oi ON oi.order_id=c.order_id AND oi.id=c.order_item_id
WHERE ($1::claim_status IS NULL OR c.status=$1)
  AND ($2::bigint IS NULL OR c.order_id=$2)
  AND ($3::text IS NULL OR o.order_number=$3)
ORDER BY c.created_at DESC,c.id DESC
OFFSET $4 LIMIT $5;`

func (repository *PostgreSQLRepository) ListClaims(ctx context.Context, filter ClaimFilter) (ClaimPage, error) {
	offset, err := claimOffset(filter)
	if err != nil {
		return ClaimPage{}, err
	}
	var status any
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	var orderID any
	if filter.OrderID != nil {
		orderID = *filter.OrderID
	}
	var orderNumber any
	if filter.OrderNumber != nil {
		orderNumber = *filter.OrderNumber
	}
	var total int64
	if err := repository.db.QueryRow(ctx, countClaimsSQL, status, orderID, orderNumber).Scan(&total); err != nil {
		return ClaimPage{}, newRepositoryFailure("count Claims", err)
	}
	rows, err := repository.db.Query(ctx, listClaimsSQL, status, orderID, orderNumber, offset, filter.Limit)
	if err != nil {
		return ClaimPage{}, newRepositoryFailure("list Claims", err)
	}
	defer rows.Close()
	items := make([]ClaimSummary, 0)
	for rows.Next() {
		item, err := scanClaimSummary(rows)
		if err != nil {
			return ClaimPage{}, newRepositoryFailure("scan Claim summary", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ClaimPage{}, newRepositoryFailure("iterate Claims", err)
	}
	return ClaimPage{Items: items, Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

const getClaimSQL = `SELECT
    c.id,c.order_id,c.order_item_id,c.reason::text,c.description,c.status::text,
    c.claimed_quantity::text,c.created_by_admin_user_id,c.created_at,c.updated_at,
    c.resolved_at,c.resolved_by_admin_user_id,c.decision_comment,
    o.order_number,o.customer_user_id,o.company_id,o.created_by_user_id,
    o.customer_number,o.customer_name,o.customer_email,o.customer_phone,
    oi.product_reference,oi.product_name,oi.product_unit,oi.quantity::text,
    oi.product_detail,oi.product_origin,oi.unit_price_cents,oi.vat_rate::text,
    oi.line_ht_exact_cents::text,oi.line_total_cents::text
FROM claims c
JOIN orders o ON o.id=c.order_id
JOIN order_items oi ON oi.order_id=c.order_id AND oi.id=c.order_item_id
WHERE c.id=$1;`

func (repository *PostgreSQLRepository) GetClaim(ctx context.Context, claimID int64) (ClaimDetail, error) {
	return getClaim(ctx, repository.db, claimID)
}

func getClaim(ctx context.Context, db claimDB, claimID int64) (ClaimDetail, error) {
	if claimID <= 0 {
		return ClaimDetail{}, ErrClaimNotFound
	}
	var detail ClaimDetail
	var reason, status, claimedQuantity, orderedQuantity, vatRate string
	var unitPrice int32
	err := db.QueryRow(ctx, getClaimSQL, claimID).Scan(
		&detail.Summary.Claim.ID, &detail.Summary.Claim.OrderID, &detail.Summary.Claim.OrderItemID,
		&reason, &detail.Summary.Claim.Description, &status, &claimedQuantity,
		&detail.Summary.Claim.CreatedByAdminUserID, &detail.Summary.Claim.CreatedAt,
		&detail.Summary.Claim.UpdatedAt, &detail.Summary.Claim.ResolvedAt,
		&detail.Summary.Claim.ResolvedByAdminUserID, &detail.Summary.Claim.DecisionComment,
		&detail.Summary.OrderNumber, &detail.Summary.CustomerUserID, &detail.Summary.CompanyID,
		&detail.Summary.CreatedByUserID, &detail.Summary.CustomerNumber, &detail.Summary.CustomerName,
		&detail.Summary.CustomerEmail, &detail.Summary.CustomerPhone,
		&detail.Summary.ProductReference, &detail.Summary.ProductName, &detail.Summary.ProductUnit,
		&orderedQuantity, &detail.Item.ProductDetail, &detail.Item.ProductOrigin, &unitPrice, &vatRate,
		&detail.Item.LineHTExactCents, &detail.Item.LineTotalCents,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimDetail{}, ErrClaimNotFound
		}
		return ClaimDetail{}, newRepositoryFailure("get Claim", err)
	}
	detail.Summary.Claim.Reason = ClaimReason(reason)
	detail.Summary.Claim.Status = ClaimStatus(status)
	detail.Summary.Claim.ClaimedQuantity, err = orders.ParseQuantity(claimedQuantity)
	if err != nil {
		return ClaimDetail{}, newRepositoryFailure("parse claimed quantity", err)
	}
	detail.Summary.OrderedQuantity, err = orders.ParseQuantity(orderedQuantity)
	if err != nil {
		return ClaimDetail{}, newRepositoryFailure("parse ordered quantity", err)
	}
	detail.Item.ProductReference = detail.Summary.ProductReference
	detail.Item.ProductName = detail.Summary.ProductName
	detail.Item.ProductUnit = detail.Summary.ProductUnit
	detail.Item.OrderedQuantity = detail.Summary.OrderedQuantity
	detail.Item.UnitPriceCents, err = orders.NewUnitPriceCents(unitPrice)
	if err != nil {
		return ClaimDetail{}, newRepositoryFailure("parse unit price", err)
	}
	detail.Item.VATRate, err = orders.ParseVATRate(vatRate)
	if err != nil {
		return ClaimDetail{}, newRepositoryFailure("parse VAT rate", err)
	}
	return detail, nil
}

const listClaimEventsSQL = `SELECT id,claim_id,event_type,created_by_admin_user_id,created_at
FROM claim_events
WHERE claim_id=$1
ORDER BY created_at,id;`

func (repository *PostgreSQLRepository) ListClaimEvents(ctx context.Context, claimID int64) ([]ClaimEvent, error) {
	return listClaimEvents(ctx, repository.db, claimID)
}

func listClaimEvents(ctx context.Context, db claimDB, claimID int64) ([]ClaimEvent, error) {
	rows, err := db.Query(ctx, listClaimEventsSQL, claimID)
	if err != nil {
		return nil, newRepositoryFailure("list Claim events", err)
	}
	defer rows.Close()
	events := make([]ClaimEvent, 0)
	for rows.Next() {
		var event ClaimEvent
		var eventType string
		if err := rows.Scan(&event.ID, &event.ClaimID, &eventType, &event.CreatedByAdminUserID, &event.CreatedAt); err != nil {
			return nil, newRepositoryFailure("scan Claim event", err)
		}
		event.EventType = ClaimEventType(eventType)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, newRepositoryFailure("iterate Claim events", err)
	}
	return events, nil
}

const getClaimOutcomeSQL = `SELECT id,claim_id,outcome_type,created_at,created_by_admin_user_id
FROM claim_outcomes
WHERE claim_id=$1;`

func (repository *PostgreSQLRepository) GetClaimOutcome(ctx context.Context, claimID int64) (*ClaimOutcome, error) {
	return getClaimOutcome(ctx, repository.db, claimID)
}

const getCreditNoteSQL = `SELECT id,claim_outcome_id,source_invoice_id,owner_user_id,owner_company_id,
       initial_amount_cents::text,remaining_amount_cents::text,created_by_admin_user_id,created_at
FROM credit_notes
WHERE claim_outcome_id=$1;`

func (repository *PostgreSQLRepository) GetCreditNote(ctx context.Context, claimOutcomeID int64) (*CreditNote, error) {
	return getCreditNote(ctx, repository.db, claimOutcomeID)
}

const getReplacementSQL = `SELECT id,claim_outcome_id,product_id,product_reference,product_name,
       product_unit,quantity::text,delivery_address,delivery_postal_code,delivery_locality,
       delivery_country,status::text,planned_delivery_date,created_by_admin_user_id,created_at,updated_at,
       prepared_by_admin_user_id,prepared_at,delivered_by_admin_user_id,delivered_at
FROM replacements
WHERE claim_outcome_id=$1;`

func (repository *PostgreSQLRepository) GetReplacement(ctx context.Context, claimOutcomeID int64) (*Replacement, error) {
	return getReplacement(ctx, repository.db, claimOutcomeID)
}

func getReplacement(ctx context.Context, db claimDB, claimOutcomeID int64) (*Replacement, error) {
	replacement, err := scanReplacement(db.QueryRow(ctx, getReplacementSQL, claimOutcomeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, newRepositoryFailure("get Replacement", err)
	}
	return &replacement, nil
}

const listReplacementEventsSQL = `SELECT id,replacement_id,event_type::text,admin_user_id,created_at
FROM replacement_events
WHERE replacement_id=$1
ORDER BY created_at,id;`

func (repository *PostgreSQLRepository) ListReplacementEvents(ctx context.Context, replacementID int64) ([]ReplacementEvent, error) {
	return listReplacementEvents(ctx, repository.db, replacementID)
}

func listReplacementEvents(ctx context.Context, db claimDB, replacementID int64) ([]ReplacementEvent, error) {
	rows, err := db.Query(ctx, listReplacementEventsSQL, replacementID)
	if err != nil {
		return nil, newRepositoryFailure("list Replacement events", err)
	}
	defer rows.Close()
	events := make([]ReplacementEvent, 0)
	for rows.Next() {
		event, err := scanReplacementEvent(rows)
		if err != nil {
			return nil, newRepositoryFailure("scan Replacement event", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, newRepositoryFailure("iterate Replacement events", err)
	}
	return events, nil
}

func getCreditNote(ctx context.Context, db claimDB, claimOutcomeID int64) (*CreditNote, error) {
	creditNote, err := scanCreditNote(db.QueryRow(ctx, getCreditNoteSQL, claimOutcomeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, newRepositoryFailure("get Credit Note", err)
	}
	return &creditNote, nil
}

func getClaimOutcome(ctx context.Context, db claimDB, claimID int64) (*ClaimOutcome, error) {
	outcome, err := scanClaimOutcome(db.QueryRow(ctx, getClaimOutcomeSQL, claimID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, newRepositoryFailure("get Claim outcome", err)
	}
	return &outcome, nil
}

func loadClaimDetail(ctx context.Context, db claimDB, claimID int64) (ClaimDetail, error) {
	// Le détail assemble le dossier, son snapshot OrderItem et son historique,
	// puis charge exclusivement la matérialisation annoncée par l'outcome.
	detail, err := getClaim(ctx, db, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	detail.Events, err = listClaimEvents(ctx, db, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	detail.Outcome, err = getClaimOutcome(ctx, db, claimID)
	if err != nil {
		return ClaimDetail{}, err
	}
	if detail.Outcome != nil {
		switch detail.Outcome.OutcomeType {
		case ClaimOutcomeCreditNote:
			detail.CreditNote, err = getCreditNote(ctx, db, detail.Outcome.ID)
		case ClaimOutcomeReplacement:
			detail.Replacement, err = getReplacement(ctx, db, detail.Outcome.ID)
			if err == nil && detail.Replacement != nil {
				detail.Replacement.Events, err = listReplacementEvents(ctx, db, detail.Replacement.ID)
			}
		}
		if err != nil {
			return ClaimDetail{}, err
		}
	}
	if err := validateClaimDetail(detail); err != nil {
		return ClaimDetail{}, newRepositoryFailure("validate Claim detail", err)
	}
	return detail, nil
}

type rowScanner interface{ Scan(...any) error }

func scanClaim(scanner rowScanner) (Claim, error) {
	var claim Claim
	var reason, status, quantity string
	err := scanner.Scan(&claim.ID, &claim.OrderID, &claim.OrderItemID, &reason, &claim.Description,
		&status, &quantity, &claim.CreatedByAdminUserID, &claim.CreatedAt, &claim.UpdatedAt,
		&claim.ResolvedAt, &claim.ResolvedByAdminUserID, &claim.DecisionComment)
	if err != nil {
		return Claim{}, err
	}
	claim.Reason = ClaimReason(reason)
	claim.Status = ClaimStatus(status)
	claim.ClaimedQuantity, err = orders.ParseQuantity(quantity)
	if err != nil {
		return Claim{}, err
	}
	return claim, nil
}

func scanClaimOutcome(scanner rowScanner) (ClaimOutcome, error) {
	var outcome ClaimOutcome
	var outcomeType string
	if err := scanner.Scan(&outcome.ID, &outcome.ClaimID, &outcomeType, &outcome.CreatedAt,
		&outcome.CreatedByAdminUserID); err != nil {
		return ClaimOutcome{}, err
	}
	outcome.OutcomeType = ClaimOutcomeType(outcomeType)
	return outcome, nil
}

func scanCreditNote(scanner rowScanner) (CreditNote, error) {
	var creditNote CreditNote
	var initialAmount, remainingAmount string
	if err := scanner.Scan(&creditNote.ID, &creditNote.ClaimOutcomeID, &creditNote.SourceInvoiceID,
		&creditNote.OwnerUserID, &creditNote.OwnerCompanyID, &initialAmount, &remainingAmount,
		&creditNote.CreatedByAdminUserID, &creditNote.CreatedAt); err != nil {
		return CreditNote{}, err
	}
	var err error
	creditNote.InitialAmount, err = orders.ParseCents(initialAmount)
	if err != nil {
		return CreditNote{}, err
	}
	creditNote.RemainingAmount, err = orders.ParseCents(remainingAmount)
	if err != nil {
		return CreditNote{}, err
	}
	return creditNote, nil
}

func scanReplacement(scanner rowScanner) (Replacement, error) {
	var replacement Replacement
	var status, quantity string
	if err := scanner.Scan(&replacement.ID, &replacement.ClaimOutcomeID, &replacement.ProductID,
		&replacement.ProductReference, &replacement.ProductName, &replacement.ProductUnit, &quantity,
		&replacement.DeliveryAddress, &replacement.DeliveryPostalCode, &replacement.DeliveryLocality,
		&replacement.DeliveryCountry, &status, &replacement.PlannedDeliveryDate,
		&replacement.CreatedByAdminUserID, &replacement.CreatedAt, &replacement.UpdatedAt,
		&replacement.PreparedByAdminUserID, &replacement.PreparedAt,
		&replacement.DeliveredByAdminUserID, &replacement.DeliveredAt); err != nil {
		return Replacement{}, err
	}
	replacement.Status = ReplacementStatus(status)
	var err error
	replacement.Quantity, err = orders.ParseQuantity(quantity)
	if err != nil {
		return Replacement{}, err
	}
	return replacement, nil
}

func scanReplacementEvent(scanner rowScanner) (ReplacementEvent, error) {
	var event ReplacementEvent
	var eventType string
	if err := scanner.Scan(&event.ID, &event.ReplacementID, &eventType, &event.AdminUserID, &event.CreatedAt); err != nil {
		return ReplacementEvent{}, err
	}
	event.EventType = ReplacementEventType(eventType)
	return event, nil
}

func scanClaimSummary(scanner rowScanner) (ClaimSummary, error) {
	var summary ClaimSummary
	var reason, status, claimedQuantity, orderedQuantity string
	err := scanner.Scan(&summary.Claim.ID, &summary.Claim.OrderID, &summary.Claim.OrderItemID,
		&reason, &summary.Claim.Description, &status, &claimedQuantity,
		&summary.Claim.CreatedByAdminUserID, &summary.Claim.CreatedAt, &summary.Claim.UpdatedAt,
		&summary.Claim.ResolvedAt, &summary.Claim.ResolvedByAdminUserID, &summary.Claim.DecisionComment,
		&summary.OrderNumber, &summary.CustomerUserID, &summary.CompanyID, &summary.CreatedByUserID,
		&summary.CustomerNumber, &summary.CustomerName, &summary.CustomerEmail, &summary.CustomerPhone,
		&summary.ProductReference, &summary.ProductName, &summary.ProductUnit, &orderedQuantity)
	if err != nil {
		return ClaimSummary{}, err
	}
	summary.Claim.Reason = ClaimReason(reason)
	summary.Claim.Status = ClaimStatus(status)
	summary.Claim.ClaimedQuantity, err = orders.ParseQuantity(claimedQuantity)
	if err != nil {
		return ClaimSummary{}, err
	}
	summary.OrderedQuantity, err = orders.ParseQuantity(orderedQuantity)
	if err != nil {
		return ClaimSummary{}, err
	}
	return summary, nil
}

type repositoryFailure struct {
	operation string
	cause     error
}

func (failure repositoryFailure) Error() string {
	return fmt.Sprintf("claims repository: %s failed", failure.operation)
}

func (failure repositoryFailure) Unwrap() error { return failure.cause }

func newRepositoryFailure(operation string, cause error) error {
	return repositoryFailure{operation: operation, cause: cause}
}
