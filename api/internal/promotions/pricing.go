package promotions

import "time"

// EffectivePriceResult contient uniquement le prix sélectionné et la raison de
// ce choix. Les montants restent des centimes CHF entiers : aucun float ni
// calcul de devise n'intervient ici.
type EffectivePriceResult struct {
	PriceCents       int32
	PromotionApplied bool
}

// EffectivePrice centralise la sélection du prix dans une fonction pure : elle
// ne consulte ni horloge, ni HTTP, ni PostgreSQL. L'appelant fournit l'instant
// logique afin que toutes ses décisions reposent sur la même mesure du temps.
//
// Les incohérences impossibles dans les données persistées reviennent
// défensivement au prix normal. Une donnée invalide ne doit jamais accorder une
// réduction. Un Product inactif reste non commandable ; ce résultat indique
// seulement qu'aucune promotion ne s'applique, et non qu'il peut être commandé.
//
// Une future couche Orders chargera Product et sa Promotion, capturera un seul
// instant, appellera cette fonction puis snapshottera PriceCents dans la ligne
// de commande.
func EffectivePrice(normalPriceCents int32, productActive bool, promotion *Promotion, now time.Time) EffectivePriceResult {
	result := EffectivePriceResult{PriceCents: normalPriceCents}
	if normalPriceCents <= 0 || promotion == nil {
		return result
	}
	if promotion.PromotionalPriceCents <= 0 || promotion.PromotionalPriceCents >= normalPriceCents {
		return result
	}
	if !isEffective(productActive, *promotion, now) {
		return result
	}
	return EffectivePriceResult{PriceCents: promotion.PromotionalPriceCents, PromotionApplied: true}
}

// starts_at est inclusif et ends_at exclusif : à l'instant exact de début la
// promotion vaut, tandis qu'à l'instant exact de fin elle ne vaut déjà plus.
// Une plage inversée ou vide est rejetée par prudence, même si Service et
// PostgreSQL empêchent normalement sa création.
func isEffective(productActive bool, promotion Promotion, now time.Time) bool {
	if !productActive || !promotion.Active {
		return false
	}
	if promotion.StartsAt != nil && promotion.EndsAt != nil && !promotion.EndsAt.After(*promotion.StartsAt) {
		return false
	}
	if promotion.StartsAt != nil && now.Before(*promotion.StartsAt) {
		return false
	}
	if promotion.EndsAt != nil && !now.Before(*promotion.EndsAt) {
		return false
	}
	return true
}
