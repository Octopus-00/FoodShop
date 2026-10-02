import {
  CatalogCategoriesResponseDto,
  CatalogProductDto,
  CatalogProductsResponseDto,
} from './catalog-api.models';
import { CatalogCategory, CatalogProduct, CatalogProductPage } from '../models/catalog.models';
import { apiUrl } from '../../../core/http/api-url';

/**
 * Frontière DTO → modèle du Catalogue. Le type générique de HttpClient n'effectue
 * aucune validation runtime : ce mapper valide les invariants ciblés puis centralise
 * le passage du snake_case au camelCase.
 */
export function catalogCategoriesFromDto(
  response: CatalogCategoriesResponseDto,
): readonly CatalogCategory[] {
  return response.categories.map((category) => ({
    id: category.id,
    name: category.name,
    iconKey: category.icon_key,
    subcategories: category.subcategories.map((subcategory) => ({
      id: subcategory.id,
      name: subcategory.name,
    })),
  }));
}

export function catalogProductFromDto(product: CatalogProductDto): CatalogProduct {
  // `has_image` pilote une interaction ; une valeur non booléenne ne doit pas être
  // interprétée silencieusement comme vraie ou fausse par l'interface.
  if (typeof product.has_image !== 'boolean') {
    throw new TypeError('Invalid catalog product image availability');
  }
  const promotionOffer = mapPromotionOffer(product);
  return {
    id: product.id,
    reference: product.reference,
    name: product.name,
    detail: product.detail,
    categoryId: product.category_id,
    subcategoryId: product.subcategory_id,
    price: {
      // Les montants et le taux sont transportés tels quels : le Catalogue affiche
      // les prix fournis et ne recalcule ni TVA ni promotion.
      normalNetCents: product.price.normal_net_cents,
      effectiveNetCents: product.price.effective_net_cents,
      normalGrossCents: product.price.normal_gross_cents,
      effectiveGrossCents: product.price.effective_gross_cents,
      vatRate: product.price.vat_rate,
      isPromotional: product.price.is_promotional,
    },
		promotionOffer,
    unit: product.unit,
    // Package V2 distingue l'unité vendue des métadonnées de contenu et, pour KG,
    // du poids d'un conditionnement. Le mapper préserve ces notions séparément.
    unitQuantity: product.unit_quantity,
    unitContentValue: product.unit_content_value,
    unitContentUnit: product.unit_content_unit,
    weightKg: product.weight_kg,
    origin: product.origin,
    available: product.available,
    imageUrl: apiUrl(product.image_url),
    // Cart validation reuses this mapper with its historical product shape, which has no
    // thumbnail_url. Treat both an explicit null and an absent field as the original fallback.
    thumbnailUrl: product.thumbnail_url == null ? null : apiUrl(product.thumbnail_url),
    hasImage: product.has_image,
  };
}

function mapPromotionOffer(product: CatalogProductDto): CatalogProduct['promotionOffer'] {
	const offer = product.promotion_offer;
	if (offer === null) return null;
	// Une offre « dès quantité » reste distincte du prix effectif courant. Ses
	// invariants minimaux sont vérifiés avant de l'exposer aux composants.
	if (
		!Number.isInteger(offer.minimum_quantity) ||
		offer.minimum_quantity < 1 ||
		!positiveSafeInteger(offer.final_net_cents) ||
		!positiveSafeInteger(offer.final_gross_cents) ||
		offer.final_net_cents >= product.price.normal_net_cents
	) {
		throw new TypeError('Invalid catalog promotion offer');
	}
	return {
		minimumQuantity: offer.minimum_quantity,
		finalNetCents: offer.final_net_cents,
		finalGrossCents: offer.final_gross_cents,
	};
}

function positiveSafeInteger(value: number): boolean {
	return Number.isSafeInteger(value) && value > 0;
}

export function catalogProductPageFromDto(
  response: CatalogProductsResponseDto,
): CatalogProductPage {
  return {
    items: response.items.map(catalogProductFromDto),
    page: response.page,
    limit: response.limit,
    total: response.total,
  };
}
