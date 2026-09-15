package claims

import "errors"

var (
	ErrAdminNotAllowed               = errors.New("claims admin not allowed")
	ErrOrderNotFound                 = errors.New("claims order not found")
	ErrOrderNotDelivered             = errors.New("claims order must be delivered")
	ErrOrderItemNotFound             = errors.New("claims order item not found")
	ErrInvalidQuantity               = errors.New("claims quantity is invalid")
	ErrClaimQuantityExceeded         = errors.New("claims quantity exceeds available order item quantity")
	ErrInvalidReason                 = errors.New("claims reason is invalid")
	ErrDescriptionRequired           = errors.New("claims description is required")
	ErrDescriptionTooLong            = errors.New("claims description exceeds 1000 characters")
	ErrInvalidClaimFilter            = errors.New("claims filter is invalid")
	ErrClaimNotFound                 = errors.New("claim not found")
	ErrClaimAlreadyResolved          = errors.New("claim already resolved")
	ErrInvalidOutcome                = errors.New("claim outcome is invalid")
	ErrInvalidDecisionComment        = errors.New("claim decision comment is invalid")
	ErrCreditNoteAmountTooSmall      = errors.New("credit note amount is too small")
	ErrReplacementProductUnavailable = errors.New("replacement product is unavailable")
	ErrReplacementNotFound           = errors.New("replacement not found")
	ErrInvalidReplacementTransition  = errors.New("invalid replacement transition")
	ErrReplacementInsufficientStock  = errors.New("replacement stock is insufficient")
)
