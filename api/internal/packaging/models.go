package packaging

// Type décrit un emballage consigné configurable. La valeur en centimes reste
// informative : elle n'entre jamais dans les totaux commerciaux d'une commande.
type Type struct {
	ID             int64
	Name           string
	UnitValueCents int32
	Active         bool
	SortOrder      int32
}
