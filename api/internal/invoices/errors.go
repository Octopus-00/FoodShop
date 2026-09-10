package invoices

import "errors"

var (
	ErrNotFound             = errors.New("invoice not found")
	ErrInvalidSource        = errors.New("invalid invoice source")
	ErrSellerMissing        = errors.New("seller settings missing")
	ErrSellerLogoMissing    = errors.New("seller logo missing or altered")
	ErrNumberExhausted      = errors.New("invoice number attempts exhausted")
	ErrInvoiceAlreadyExists = errors.New("invoice already exists")
	ErrPDFNotGenerated      = errors.New("invoice PDF not generated")
	ErrPDFIntegrity         = errors.New("invoice PDF integrity failure")
	ErrPDFNotReady          = errors.New("invoice PDF not ready")
	ErrPDFInvariant         = errors.New("invoice PDF invariant failure")
)
