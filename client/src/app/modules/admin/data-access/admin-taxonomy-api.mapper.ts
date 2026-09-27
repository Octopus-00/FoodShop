// Le mapper traduit le snake_case HTTP sans reconstruire la hiérarchie ni son ordre côté client.
import {
  AdminCategory,
  AdminCategoryDto,
  AdminSubcategory,
  AdminSubcategoryDto,
} from './admin-taxonomy-api.models';

export function mapAdminCategoriesEnvelope(value: unknown): AdminCategory[] {
  const envelope = record(value);
  exactKeys(envelope, ['categories']);
  const items = envelope['categories'];
  if (!Array.isArray(items)) throw new Error('Invalid categories response');
  return items.map(mapCategory);
}

export function mapAdminCategoryEnvelope(value: unknown): AdminCategory {
  const envelope = record(value);
  exactKeys(envelope, ['category']);
  return mapCategory(envelope['category']);
}

export function mapAdminSubcategoriesEnvelope(value: unknown): AdminSubcategory[] {
  const envelope = record(value);
  exactKeys(envelope, ['subcategories']);
  const items = envelope['subcategories'];
  if (!Array.isArray(items)) throw new Error('Invalid subcategories response');
  return items.map(mapSubcategory);
}

export function mapAdminSubcategoryEnvelope(value: unknown): AdminSubcategory {
  const envelope = record(value);
  exactKeys(envelope, ['subcategory']);
  return mapSubcategory(envelope['subcategory']);
}

function mapCategory(value: unknown): AdminCategory {
  const item = record(value);
  exactKeys(item, ['id', 'name', 'active', 'created_at', 'updated_at']);
  const dto: AdminCategoryDto = {
    id: canonicalID(item, 'id'),
    name: stringField(item, 'name'),
    active: booleanField(item, 'active'),
    created_at: stringField(item, 'created_at'),
    updated_at: stringField(item, 'updated_at'),
  };
  return {
    id: dto.id,
    name: dto.name,
    active: dto.active,
    createdAt: dto.created_at,
    updatedAt: dto.updated_at,
  };
}

function mapSubcategory(value: unknown): AdminSubcategory {
  const item = record(value);
  exactKeys(item, ['id', 'category_id', 'name', 'active', 'created_at', 'updated_at']);
  const dto: AdminSubcategoryDto = {
    id: canonicalID(item, 'id'),
    category_id: canonicalID(item, 'category_id'),
    name: stringField(item, 'name'),
    active: booleanField(item, 'active'),
    created_at: stringField(item, 'created_at'),
    updated_at: stringField(item, 'updated_at'),
  };
  return {
    id: dto.id,
    categoryId: dto.category_id,
    name: dto.name,
    active: dto.active,
    createdAt: dto.created_at,
    updatedAt: dto.updated_at,
  };
}

function record(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('Invalid taxonomy response');
  }
  return value as Record<string, unknown>;
}

function exactKeys(value: Record<string, unknown>, expected: readonly string[]): void {
  const actual = Object.keys(value).sort();
  const wanted = [...expected].sort();
  if (actual.length !== wanted.length || actual.some((key, index) => key !== wanted[index])) {
    throw new Error('Invalid taxonomy fields');
  }
}

function stringField(value: Record<string, unknown>, key: string): string {
  const field = value[key];
  if (typeof field !== 'string') throw new Error(`Invalid taxonomy ${key}`);
  return field;
}

function booleanField(value: Record<string, unknown>, key: string): boolean {
  const field = value[key];
  if (typeof field !== 'boolean') throw new Error(`Invalid taxonomy ${key}`);
  return field;
}

function canonicalID(value: Record<string, unknown>, key: string): string {
  const id = stringField(value, key);
  const maxInt64 = '9223372036854775807';
  if (
    !/^[1-9]\d*$/.test(id) ||
    id.length > maxInt64.length ||
    (id.length === maxInt64.length && id > maxInt64)
  ) {
    throw new Error(`Invalid taxonomy ${key}`);
  }
  return id;
}
