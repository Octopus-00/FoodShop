package orders

import "sort"

const maxCheckoutItems = 150

// CheckoutIdentity est la vue étroite fournie au futur Service Orders.
// Role et CustomerType servent seulement à choisir une première route : les
// faits persistants seront rechargés et validés dans la future transaction.
type CheckoutIdentity struct {
	UserID       int64
	Role         string
	CustomerType string
}

// CheckoutRequest contient uniquement les valeurs contrôlées par l'appelant.
// Quantity reste du texte afin qu'aucune conversion flottante ne précède le
// parsing décimal exact du domaine.
type CheckoutRequest struct {
	IdempotencyKey string
	CompanyID      *int64
	Items          []CheckoutItemRequest
}

type CheckoutItemRequest struct {
	ProductID int64
	Quantity  string
}

// ParsedCheckoutRequest est une copie canonique prête pour les prochaines
// étapes transactionnelles. Ses Items sont triés par ProductID : l'ordre du
// tableau client ne change ainsi ni l'identité logique de la demande ni l'ordre
// de verrouillage. Leurs quantités exactes ne devront plus être reparsées.
type ParsedCheckoutRequest struct {
	IdempotencyKey string
	CompanyID      *int64
	Items          []ParsedCheckoutItem
}

type ParsedCheckoutItem struct {
	ProductID int64
	Quantity  Quantity
}

// ValidateCheckoutIdentity contrôle seulement l'identifiant structurel. Les
// Role, CustomerType et états actifs relèvent de la résolution transactionnelle.
func ValidateCheckoutIdentity(identity CheckoutIdentity) error {
	if identity.UserID <= 0 {
		return ErrInvalidCheckoutIdentity
	}
	return nil
}

// ValidateCheckoutRequest exécute uniquement les contrôles indépendants de
// PostgreSQL. Elle ne modifie jamais la requête ni ses slices et pointeurs.
func ValidateCheckoutRequest(request CheckoutRequest) (ParsedCheckoutRequest, error) {
	if err := ValidateIdempotencyKey(request.IdempotencyKey); err != nil {
		return ParsedCheckoutRequest{}, err
	}
	if len(request.Items) == 0 {
		return ParsedCheckoutRequest{}, ErrEmptyOrderItems
	}
	if len(request.Items) > maxCheckoutItems {
		return ParsedCheckoutRequest{}, ErrTooManyItems
	}

	var companyID *int64
	if request.CompanyID != nil {
		if *request.CompanyID <= 0 {
			return ParsedCheckoutRequest{}, ErrInvalidCheckoutCompany
		}
		copiedCompanyID := *request.CompanyID
		companyID = &copiedCompanyID
	}

	items := make([]ParsedCheckoutItem, 0, len(request.Items))
	seenProducts := make(map[int64]struct{}, len(request.Items))
	for _, item := range request.Items {
		if item.ProductID <= 0 {
			return ParsedCheckoutRequest{}, ErrInvalidProductID
		}
		if _, duplicate := seenProducts[item.ProductID]; duplicate {
			return ParsedCheckoutRequest{}, ErrDuplicateCheckoutProduct
		}
		seenProducts[item.ProductID] = struct{}{}

		quantity, err := ParseQuantity(item.Quantity)
		if err != nil {
			return ParsedCheckoutRequest{}, err
		}
		items = append(items, ParsedCheckoutItem{ProductID: item.ProductID, Quantity: quantity})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ProductID < items[j].ProductID })

	return ParsedCheckoutRequest{
		IdempotencyKey: request.IdempotencyKey,
		CompanyID:      companyID,
		Items:          items,
	}, nil
}
