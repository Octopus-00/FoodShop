import { CatalogProduct } from '../models/catalog.models';
import { CartLine } from '../models/cart.models';
import { catalogProductFromDto } from './catalog-api.mapper';
import {
  CartValidationRequestDto,
  CartValidationResponseDto,
} from './cart-validation-api.models';

const CANONICAL_ID = /^[1-9][0-9]*$/;
const UNITS = new Set(['KG', 'G', 'L', 'ML', 'PIECE', 'BOUTEILLE', 'COLIS']);

export interface CartValidationResult {
  readonly products: readonly CatalogProduct[];
  readonly unavailableProductIds: readonly string[];
}

export function cartValidationRequestFromLines(
  lines: readonly CartLine[],
): CartValidationRequestDto {
  return {
    items: lines.map((line) => ({ product_id: line.productId, quantity: line.quantity })),
  };
}

export function cartValidationResultFromDto(value: unknown): CartValidationResult {
  // La réponse HTTP reste inconnue jusqu'à cette validation runtime : une forme partielle,
  // ambiguë ou dupliquée ne doit jamais rafraîchir silencieusement le panier.
  if (
    !isRecord(value) ||
    !hasOnlyFields(value, ['items', 'unavailable_product_ids']) ||
    !Array.isArray(value['items']) ||
    !Array.isArray(value['unavailable_product_ids'])
  ) {
    throw new TypeError('Invalid cart validation response');
  }
  const products = value['items'].map((item) => {
    assertProductDto(item);
    return catalogProductFromDto(item);
  });
  const unavailable = value['unavailable_product_ids'].map((id) => {
    if (typeof id !== 'string' || !CANONICAL_ID.test(id)) {
      throw new TypeError('Invalid unavailable product ID');
    }
    return id;
  });
  const ids = [...products.map((product) => product.id), ...unavailable];
  if (new Set(ids).size !== ids.length) {
    throw new TypeError('Duplicate cart validation product');
  }
  return {
    products: Object.freeze(products),
    unavailableProductIds: Object.freeze(unavailable),
  };
}

function assertProductDto(
  value: unknown,
): asserts value is CartValidationResponseDto['items'][number] {
  if (!isRecord(value) || !hasOnlyProductShape(value)) {
    throw new TypeError('Invalid cart product');
  }
  const price = value['price'];
  if (
    !isRecord(price) ||
    !hasOnlyFields(price, [
      'normal_net_cents',
      'effective_net_cents',
      'normal_gross_cents',
      'effective_gross_cents',
      'vat_rate',
      'is_promotional',
    ]) ||
    !safeCents(price['normal_net_cents']) ||
    !safeCents(price['effective_net_cents']) ||
    !safeCents(price['normal_gross_cents']) ||
    !safeCents(price['effective_gross_cents']) ||
    typeof price['vat_rate'] !== 'string' ||
    typeof price['is_promotional'] !== 'boolean'
  ) {
    throw new TypeError('Invalid cart product price');
  }
  for (const id of [value['id'], value['category_id'], value['subcategory_id']]) {
    if (typeof id !== 'string' || !CANONICAL_ID.test(id)) {
      throw new TypeError('Invalid cart product ID');
    }
  }
  if (
    typeof value['reference'] !== 'string' ||
    typeof value['name'] !== 'string' ||
    !nullableString(value['detail']) ||
    typeof value['unit'] !== 'string' ||
    !UNITS.has(value['unit']) ||
    !nullableString(value['unit_quantity']) ||
    !nullableString(value['unit_content_value']) ||
    !(
      value['unit_content_unit'] === null ||
      (typeof value['unit_content_unit'] === 'string' && UNITS.has(value['unit_content_unit']))
    ) ||
    !nullableString(value['weight_kg']) ||
    !nullableString(value['origin']) ||
    typeof value['available'] !== 'boolean' ||
    typeof value['image_url'] !== 'string' ||
    !(!('thumbnail_url' in value) || nullableString(value['thumbnail_url'])) ||
    typeof value['has_image'] !== 'boolean'
  ) {
    throw new TypeError('Invalid cart product fields');
  }
}

function hasOnlyProductShape(value: Record<string, unknown>): boolean {
  const fields = [
    'id',
    'reference',
    'name',
    'detail',
    'category_id',
    'subcategory_id',
    'price',
		'promotion_offer',
    'unit',
    'unit_quantity',
    'unit_content_value',
    'unit_content_unit',
    'weight_kg',
    'origin',
    'available',
    'image_url',
    'has_image',
  ];
  if (!hasOnlyFields(value, fields, ['thumbnail_url'])) return false;
	const offer = value['promotion_offer'];
	return offer === null || (
		isRecord(offer) &&
		hasOnlyFields(offer, ['minimum_quantity', 'final_net_cents', 'final_gross_cents']) &&
		Number.isInteger(offer['minimum_quantity']) &&
		(offer['minimum_quantity'] as number) > 0 &&
		safePositiveCents(offer['final_net_cents']) &&
		safePositiveCents(offer['final_gross_cents'])
	);
}

function hasOnlyFields(
  value: Record<string, unknown>,
  fields: readonly string[],
  optionalFields: readonly string[] = [],
): boolean {
  return fields.every((field) => field in value) &&
    Object.keys(value).every((field) => fields.includes(field) || optionalFields.includes(field));
}

function safeCents(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function safePositiveCents(value: unknown): value is number {
	return safeCents(value) && value > 0;
}

function nullableString(value: unknown): value is string | null {
  return value === null || typeof value === 'string';
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
