package invoices

import "context"

// ClientIdentity contient uniquement les faits issus de la session qui
// choisissent la portée historique. La permission Employee courante n'en fait
// volontairement pas partie.
type ClientIdentity struct {
	UserID       int64
	Role         string
	CustomerType string
}

type ClientReader struct{ reader *Reader }

func NewClientReader(db Executor) *ClientReader {
	return &ClientReader{reader: NewReader(db)}
}

const (
	clientInvoiceByIndividualSQL = invoiceAggregateSelect + `
WHERE i.order_id=$1 AND o.customer_user_id=$2`
	clientInvoiceByCompanySQL = invoiceAggregateSelect + `
WHERE i.order_id=$1
  AND o.company_id=(SELECT id FROM companies WHERE main_account_user_id=$2)`
	clientInvoiceByEmployeeSQL = invoiceAggregateSelect + `
WHERE i.order_id=$1 AND o.created_by_user_id=$2`
)

// GetByOrderID applique l'ownership dans la requête qui charge l'Invoice. Une
// Invoice absente et une Invoice étrangère produisent donc toutes deux ErrNotFound.
func (reader *ClientReader) GetByOrderID(ctx context.Context, identity ClientIdentity, orderID int64) (Invoice, error) {
	if !clientInvoiceIdentitySupported(identity) || orderID <= 0 {
		return Invoice{}, ErrNotFound
	}
	switch {
	case identity.Role == "USER" && identity.CustomerType == "INDIVIDUAL":
		return reader.reader.get(ctx, clientInvoiceByIndividualSQL, orderID, identity.UserID)
	case identity.Role == "USER" && identity.CustomerType == "COMPANY":
		return reader.reader.get(ctx, clientInvoiceByCompanySQL, orderID, identity.UserID)
	case identity.Role == "EMPLOYEE":
		return reader.reader.get(ctx, clientInvoiceByEmployeeSQL, orderID, identity.UserID)
	default:
		return Invoice{}, ErrNotFound
	}
}
