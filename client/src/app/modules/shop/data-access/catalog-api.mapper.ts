import {
  CatalogCategoriesResponseDto,
  CatalogProductDto,
  CatalogProductsResponseDto,
} from './catalog-api.models';
import { CatalogCategory, CatalogProduct, CatalogProductPage } from '../models/catalog.models';

export function catalogCategoriesFromDto(
  response: CatalogCategoriesResponseDto,
): readonly CatalogCategory[] {
  return response.categories.map((category) => ({
    id: category.id,
    name: category.name,
    subcategories: category.subcategories.map((subcategory) => ({
      id: subcategory.id,
      name: subcategory.name,
    })),
  }));
}

export function catalogProductFromDto(product: CatalogProductDto): CatalogProduct {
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
      normalNetCents: product.price.normal_net_cents,
      effectiveNetCents: product.price.effective_net_cents,
      normalGrossCents: product.price.normal_gross_cents,
      effectiveGrossCents: product.price.effective_gross_cents,
      vatRate: product.price.vat_rate,
      isPromotional: product.price.is_promotional,
    },
		promotionOffer,
    unit: product.unit,
    unitQuantity: product.unit_quantity,
    unitContentValue: product.unit_content_value,
    unitContentUnit: product.unit_content_unit,
    weightKg: product.weight_kg,
    origin: product.origin,
    available: product.available,
    imageUrl: product.image_url,
    hasImage: product.has_image,
  };
}

function mapPromotionOffer(product: CatalogProductDto): CatalogProduct['promotionOffer'] {
	const offer = product.promotion_offer;
	if (offer === null) return null;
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
