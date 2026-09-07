package settings

import "time"

// SellerSettings est l'identité vendeur modifiable. Les pointeurs reproduisent
// les valeurs SQL optionnelles et l'empreinte conserve exactement 32 octets.
type SellerSettings struct {
	LegalName, Address, PostalCode, Locality, Country string
	UID, VATNumber                                    *string
	Email, Phone                                      string
	LogoPath                                          *string
	LogoSHA256                                        *[32]byte
	UpdatedAt                                         time.Time
}

type UpdateSellerSettingsInput struct {
	LegalName, Address, PostalCode, Locality, Country string
	UID, VATNumber                                    *string
	Email, Phone                                      string
	ExpectedUpdatedAt                                 time.Time
}

// InvoiceSellerSnapshot est une copie par valeur destinée à une future Invoice.
// La clé logo désigne un fichier immuable ; l'empreinte permettra sa vérification.
type InvoiceSellerSnapshot struct {
	LegalName, Address, PostalCode, Locality, Country string
	UID, VATNumber                                    *string
	Email, Phone                                      string
	LogoPath                                          *string
	LogoSHA256                                        *[32]byte
}

func BuildInvoiceSellerSnapshot(source SellerSettings) InvoiceSellerSnapshot {
	return InvoiceSellerSnapshot{
		LegalName: source.LegalName, Address: source.Address, PostalCode: source.PostalCode,
		Locality: source.Locality, Country: source.Country, UID: copyText(source.UID),
		VATNumber: copyText(source.VATNumber), Email: source.Email, Phone: source.Phone,
		LogoPath: copyText(source.LogoPath), LogoSHA256: copyHash(source.LogoSHA256),
	}
}

func copyText(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func copyHash(value *[32]byte) *[32]byte {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
