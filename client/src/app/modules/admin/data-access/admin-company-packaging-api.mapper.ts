import { CreatedPackagingMovement, PackagingBalanceItem, PackagingMovement, PackagingMovementType } from './admin-company-packaging-api.models';

const positiveInt64 = /^[1-9][0-9]{0,18}$/;
const signedDecimal = /^(?:0|-?[1-9][0-9]*)$/;
const maxInt64 = 9223372036854775807n;
const movementTypes = new Set<PackagingMovementType>(['DELIVERY', 'RETURN', 'ADJUSTMENT', 'OPENING_BALANCE']);

function record(value: unknown, keys: readonly string[]): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error('Invalid packaging response');
  const result = value as Record<string, unknown>;
  const actual = Object.keys(result).sort();
  const expected = [...keys].sort();
  if (actual.length !== expected.length || actual.some((key, index) => key !== expected[index])) throw new Error('Invalid packaging response');
  return result;
}

function id(value: unknown): string {
  if (typeof value !== 'string' || !positiveInt64.test(value) || BigInt(value) > maxInt64) throw new Error('Invalid packaging identifier');
  return value;
}

function integerString(value: unknown): bigint {
  if (typeof value !== 'string' || !signedDecimal.test(value)) throw new Error('Invalid packaging quantity');
  return BigInt(value);
}

function timestamp(value: unknown): string {
  if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T/.test(value) || Number.isNaN(Date.parse(value))) throw new Error('Invalid packaging timestamp');
  return value;
}

function movement(value: unknown): PackagingMovement {
  const item = record(value, ['id', 'packaging_type_id', 'packaging_type_name', 'movement_type', 'quantity_delta', 'occurred_at', 'order_id', 'reason', 'created_by_user_id', 'created_at']);
  if (typeof item['packaging_type_name'] !== 'string' || item['packaging_type_name'].length === 0 || item['packaging_type_name'].length > 100) throw new Error('Invalid packaging type name');
  if (typeof item['movement_type'] !== 'string' || !movementTypes.has(item['movement_type'] as PackagingMovementType)) throw new Error('Invalid packaging movement type');
  if (item['order_id'] !== null && typeof item['order_id'] !== 'string') throw new Error('Invalid packaging order');
  if (item['reason'] !== null && (typeof item['reason'] !== 'string' || item['reason'].length > 500)) throw new Error('Invalid packaging reason');
  return {
    id: id(item['id']), packagingTypeId: id(item['packaging_type_id']), packagingTypeName: item['packaging_type_name'],
    movementType: item['movement_type'] as PackagingMovementType, quantityDelta: integerString(item['quantity_delta']),
    occurredAt: timestamp(item['occurred_at']), orderId: item['order_id'] === null ? null : id(item['order_id']),
    reason: item['reason'] as string | null, createdByUserId: id(item['created_by_user_id']), createdAt: timestamp(item['created_at']),
  };
}

/** Vérifie les projections imbriquées de solde et d'historique avant leur affichage dans le détail Company. */
export function mapPackagingBalance(value: unknown): readonly PackagingBalanceItem[] {
  const response = record(value, ['items']);
  if (!Array.isArray(response['items'])) throw new Error('Invalid packaging balance');
  const items = response['items'].map((value) => {
    const item = record(value, ['packaging_type_id', 'name', 'unit_value_cents', 'active', 'sort_order', 'balance']);
    if (typeof item['name'] !== 'string' || item['name'].length === 0 || item['name'].length > 100 || typeof item['active'] !== 'boolean' ||
      typeof item['unit_value_cents'] !== 'number' || !Number.isSafeInteger(item['unit_value_cents']) || item['unit_value_cents'] < 0 ||
      typeof item['sort_order'] !== 'number' || !Number.isSafeInteger(item['sort_order']) || item['sort_order'] < 1) throw new Error('Invalid packaging balance item');
    return { packagingTypeId: id(item['packaging_type_id']), name: item['name'], unitValueCents: item['unit_value_cents'], active: item['active'], sortOrder: item['sort_order'], balance: integerString(item['balance']) };
  });
  for (let index = 1; index < items.length; index++) {
    const previous = items[index - 1], current = items[index];
    if (current.sortOrder < previous.sortOrder || (current.sortOrder === previous.sortOrder && BigInt(current.packagingTypeId) <= BigInt(previous.packagingTypeId))) throw new Error('Invalid packaging balance order');
  }
  return items;
}

export function mapPackagingMovements(value: unknown): readonly PackagingMovement[] {
  const response = record(value, ['items']);
  if (!Array.isArray(response['items'])) throw new Error('Invalid packaging history');
  return response['items'].map(movement);
}

export function mapCreatedPackagingMovement(value: unknown): CreatedPackagingMovement {
  const response = record(value, ['movement', 'balance']);
  return { movement: movement(response['movement']), balance: integerString(response['balance']) };
}
