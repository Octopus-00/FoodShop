package orders

import "errors"

// Erreurs Repository : elles décrivent un fait persistant reconnu sans laisser
// remonter pgx.ErrNoRows, un code SQL ou le message sensible du pilote.
var (
	ErrCustomerNotFound           = errors.New("order customer not found")
	ErrCompanyNotFound            = errors.New("order company not found")
	ErrEmployeePermissionNotFound = errors.New("order employee permission not found")
	ErrProductNotFound            = errors.New("order product not found")
	ErrStockNotFound              = errors.New("order stock not found")
	ErrOrderNotFound              = errors.New("order not found")
	ErrOrderNumberConflict        = errors.New("order number conflict")
)

// Erreurs Service : elles expriment les politiques de création d'une commande.
// L'activité d'une Tax Category n'en fait volontairement pas partie : un Product
// déjà associé continue d'utiliser son taux même si cette catégorie est inactive.
var (
	ErrInvalidCheckoutIdentity         = errors.New("invalid checkout identity")
	ErrEmptyOrderItems                 = errors.New("order items must not be empty")
	ErrInvalidProductID                = errors.New("invalid order product id")
	ErrInvalidCheckoutCompany          = errors.New("invalid checkout company")
	ErrIncompleteDeliveryAddress       = errors.New("incomplete delivery address")
	ErrIncompleteCustomerProfile       = errors.New("incomplete customer profile")
	ErrDeliveryConfigurationMissing    = errors.New("delivery configuration missing")
	ErrInvalidDeliveryConfiguration    = errors.New("invalid delivery configuration")
	ErrOrderNumberRetriesExhausted     = errors.New("order number retries exhausted")
	ErrIdempotencyReconciliationFailed = errors.New("idempotency reconciliation failed")
	ErrCustomerInactive                = errors.New("order customer inactive")
	ErrCompanyInactive                 = errors.New("order company inactive")
	ErrEmployeePermissionInactive      = errors.New("order employee permission inactive")
	ErrCompanyShopClosed               = errors.New("company shop closed")
	ErrInvalidCustomerRole             = errors.New("invalid order customer role")
	ErrProductInactive                 = errors.New("order product inactive")
	ErrUnsupportedProductUnit          = errors.New("unsupported order product unit")
	ErrInvalidPackageWeight            = errors.New("invalid order package weight")
	ErrInsufficientStock               = errors.New("insufficient order stock")
	ErrInvalidOrderTransition          = errors.New("invalid order transition")
	ErrMalformedOrder                  = errors.New("malformed order")
	ErrIdempotencyConflict             = errors.New("order idempotency conflict")
	ErrTooManyItems                    = errors.New("too many order items")
	ErrMinimumOrderAmount              = errors.New("minimum order amount not reached")
	ErrStaleOrder                      = errors.New("stale order")
	ErrOrderItemNotFound               = errors.New("order item not found")
	ErrDuplicateOrderProduct           = errors.New("duplicate order product")
	ErrLastOrderItem                   = errors.New("last order item cannot be removed")
	ErrPaymentAlreadyRecorded          = errors.New("order payment already recorded")
	ErrPaymentOrderState               = errors.New("order state does not allow payment")
	ErrInvoiceRequired                 = errors.New("order invoice required")
	ErrInvalidPackaging                = errors.New("invalid delivered packaging")
	ErrPackagingInvoiceRequired        = errors.New("company order invoice required for packaging")
	ErrOrderAlreadyCancelled           = errors.New("order already cancelled")
	ErrCancellationPaymentState        = errors.New("order payment state does not allow cancellation")
)
