package orders

import (
	"time"

	"foodshop/api/internal/promotions"
)

// Ces types nommés évitent de disperser des chaînes sans signification métier.
// Leurs constantes reprennent exactement les enums PostgreSQL de la migration 002.
type OrderStatus string

const (
	OrderStatusPending     OrderStatus = "PENDING"
	OrderStatusValidated   OrderStatus = "VALIDATED"
	OrderStatusPreparation OrderStatus = "PREPARATION"
	OrderStatusDelivery    OrderStatus = "DELIVERY"
	OrderStatusDelivered   OrderStatus = "DELIVERED"
	OrderStatusCancelled   OrderStatus = "CANCELLED"
)

type PaymentMode string

// OrderCustomerType is the commercial classification frozen at checkout.
type OrderCustomerType string

const (
	OrderCustomerTypeIndividual OrderCustomerType = "INDIVIDUAL"
	OrderCustomerTypeCompany    OrderCustomerType = "COMPANY"
)

const (
	PaymentModeInvoice  PaymentMode = "INVOICE"
	PaymentModeDelivery PaymentMode = "DELIVERY"
)

type PaymentStatus string

const (
	PaymentStatusPending PaymentStatus = "PENDING"
	PaymentStatusPaid    PaymentStatus = "PAID"
	PaymentStatusOverdue PaymentStatus = "OVERDUE"
)

// LinePricingModel versionne la formule figée dans les snapshots de ligne.
type LinePricingModel string

const (
	LinePricingModelLegacy    LinePricingModel = "LEGACY"
	LinePricingModelPackageV2 LinePricingModel = "PACKAGE_V2"
)

type OrderEventType string

const (
	OrderEventCreated                OrderEventType = "CREATED"
	OrderEventValidated              OrderEventType = "VALIDATED"
	OrderEventPreparationStarted     OrderEventType = "PREPARATION_STARTED"
	OrderEventDeliveryStarted        OrderEventType = "DELIVERY_STARTED"
	OrderEventDelivered              OrderEventType = "DELIVERED"
	OrderEventCancelled              OrderEventType = "CANCELLED"
	OrderEventItemAdded              OrderEventType = "ITEM_ADDED"
	OrderEventItemUpdated            OrderEventType = "ITEM_UPDATED"
	OrderEventItemRemoved            OrderEventType = "ITEM_REMOVED"
	OrderEventPaymentReceived        OrderEventType = "PAYMENT_RECEIVED"
	OrderEventPaymentSettledByCredit OrderEventType = "PAYMENT_SETTLED_BY_CREDIT"
)

// IsValid ferme le domaine Go sur les valeurs de l'enum PostgreSQL.
func (eventType OrderEventType) IsValid() bool {
	switch eventType {
	case OrderEventCreated,
		OrderEventValidated,
		OrderEventPreparationStarted,
		OrderEventDeliveryStarted,
		OrderEventDelivered,
		OrderEventCancelled,
		OrderEventItemAdded,
		OrderEventItemUpdated,
		OrderEventItemRemoved,
		OrderEventPaymentReceived,
		OrderEventPaymentSettledByCredit:
		return true
	default:
		return false
	}
}

// OptionalIdempotencyHash représente le BYTEA nullable des Orders historiques.
// Ses champs privés empêchent un appelant de modifier indirectement le tableau.
// La commande de création emploie directement [32]byte car son hash est obligatoire.
type OptionalIdempotencyHash struct {
	value [32]byte
	valid bool
}

func NewOptionalIdempotencyHash(value [32]byte) OptionalIdempotencyHash {
	return OptionalIdempotencyHash{value: value, valid: true}
}

// Value retourne une copie du hash et indique si la colonne SQL était non NULL.
func (hash OptionalIdempotencyHash) Value() ([32]byte, bool) {
	return hash.value, hash.valid
}

// Order correspond aux 25 colonnes réelles de la table orders après 049.
// Les pointeurs reproduisent uniquement les colonnes SQL réellement nullables.
type Order struct {
	ID              int64
	OrderNumber     string
	CustomerUserID  int64
	CompanyID       *int64
	CreatedByUserID int64
	CustomerType    *OrderCustomerType
	Status          OrderStatus
	PaymentMode     PaymentMode
	PaymentStatus   PaymentStatus

	PlannedDeliveryDate time.Time
	CustomerNumber      *string
	CustomerName        *string
	CustomerEmail       *string
	CustomerPhone       *string
	DeliveryAddress     string
	DeliveryPostalCode  string
	DeliveryLocality    string
	DeliveryCountry     string

	CreatedAt              time.Time
	UpdatedAt              time.Time
	IdempotencyKey         *string
	IdempotencyRequestHash OptionalIdempotencyHash
	TotalHTExact           ExactAmount
	TotalHT                Cents
	TotalVAT               Cents
	CashRounding           CashRoundingCents
	TotalTTC               Cents
	TTCRoundingPolicy      TTCRoundingPolicy
}

// OrderItem est un snapshot historique. ProductID est nullable parce que la FK
// utilise ON DELETE SET NULL ; les autres nullabilités suivent la table réelle.
type OrderItem struct {
	ID               int64
	OrderID          int64
	ProductID        *int64
	ProductReference string
	ProductName      string
	ProductDetail    *string
	Quantity         Quantity
	UnitPrice        UnitPriceCents
	LineTotal        Cents
	CreatedAt        time.Time
	ProductOrigin    *string
	ProductUnit      string
	VATRate          VATRate
	LineHTExact      ExactAmount
	PricingModel     LinePricingModel
	PackageWeightKG  *string
}

// OrderEvent conserve le modèle volontairement simple de la migration 014.
type OrderEvent struct {
	ID              int64
	OrderID         int64
	EventType       OrderEventType
	CreatedByUserID *int64
	Item            *OrderEventItemChange
	CreatedAt       time.Time
}

// OrderEventItemChange conserve les identifiants et libellés au moment de
// l'action. Les pointeurs de quantité représentent exactement les NULL SQL.
type OrderEventItemChange struct {
	OrderItemID      int64
	ProductID        int64
	ProductReference string
	ProductName      string
	QuantityBefore   *Quantity
	QuantityAfter    *Quantity
}

// ResolvedCustomer contient le propriétaire commercial, l'acteur réel et les
// snapshots déjà choisis par la future résolution Individual/Company/Employee.
type ResolvedCustomer struct {
	CustomerUserID  int64
	CompanyID       *int64
	CreatedByUserID int64
	CustomerType    OrderCustomerType
	PaymentMode     PaymentMode

	CustomerNumber     *string
	CustomerName       *string
	CustomerEmail      *string
	CustomerPhone      *string
	DeliveryAddress    string
	DeliveryPostalCode string
	DeliveryLocality   string
	DeliveryCountry    string
}

// CreateOrderRecord ne contient que des valeurs déjà validées ou calculées.
// Le futur Repository les insérera sans recalculer prix, TVA, date ou adresse.
type CreateOrderRecord struct {
	OrderNumber            string
	Customer               ResolvedCustomer
	Status                 OrderStatus
	PaymentStatus          PaymentStatus
	PlannedDeliveryDate    time.Time
	IdempotencyKey         string
	IdempotencyRequestHash [32]byte
	TotalHTExact           ExactAmount
	TotalHT                Cents
	TotalVAT               Cents
	CashRounding           CashRoundingCents
	TotalTTC               Cents
	TTCRoundingPolicy      TTCRoundingPolicy
}

// CreateOrderItemRecord exige un Product courant. Seul le modèle historique
// OrderItem rend cet identifiant optionnel après une éventuelle suppression.
type CreateOrderItemRecord struct {
	ProductID        int64
	ProductReference string
	ProductName      string
	ProductDetail    *string
	ProductOrigin    *string
	ProductUnit      string
	Quantity         Quantity
	UnitPrice        UnitPriceCents
	VATRate          VATRate
	LineHTExact      ExactAmount
	LineTotal        Cents
	PricingModel     LinePricingModel
	PackageWeightKG  *string
}

// LockedProduct est la vue étroite nécessaire au futur calcul Checkout.
// Promotion réutilise le fait persistant existant ; EffectivePrice restera la
// fonction promotions chargée de choisir entre prix normal et promotionnel.
type LockedProduct struct {
	ID                int64
	Reference         string
	Name              string
	Detail            *string
	Origin            *string
	Unit              string
	WeightKG          *string
	Active            bool
	NormalPrice       UnitPriceCents
	TaxCategoryID     int64
	VATRate           VATRate
	TaxCategoryActive bool
	Promotion         *promotions.Promotion
}

// StockMilliUnits autorise zéro, contrairement à Quantity qui représente une
// quantité commandée strictement positive. PostgreSQL garantit la non-négativité.
type StockMilliUnits int64

// Covers compare directement les milli-unités exactes du stock et de la
// quantité. Une valeur de stock négative, impossible en PostgreSQL mais
// constructible artificiellement dans ce package, est refusée défensivement.
func (stock StockMilliUnits) Covers(quantity Quantity) bool {
	return stock >= 0 && quantity.milliUnits > 0 && int64(stock) >= quantity.milliUnits
}

type LockedStock struct {
	ProductID int64
	Available StockMilliUnits
}

// IdempotencyResult est un type somme fermé au package : un type switch donne
// exactement absent, même hash ou hash différent, sans booléens contradictoires.
type IdempotencyResult interface {
	isIdempotencyResult()
}

type IdempotencyAbsent struct{}

func (IdempotencyAbsent) isIdempotencyResult() {}

type IdempotencyMatch struct {
	Order Order
}

func (IdempotencyMatch) isIdempotencyResult() {}

type IdempotencyMismatch struct {
	ExistingOrderID int64
}

func (IdempotencyMismatch) isIdempotencyResult() {}
