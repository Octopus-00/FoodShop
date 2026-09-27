import { AdminPackagingType } from './admin-packaging-types-api.models';

const canonicalPositiveInt64 = /^[1-9][0-9]{0,18}$/;
const maxInt64 = 9223372036854775807n;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

// Chaque entrée inconnue est validée à l'exécution avant sa conversion vers le modèle Admin.
function mapType(value: unknown): AdminPackagingType {
  if (!isRecord(value)) throw new Error('Invalid packaging type');
  const { id, name, unit_value_cents, active, sort_order } = value;
  if (
    typeof id !== 'string' ||
    !canonicalPositiveInt64.test(id) ||
    BigInt(id) > maxInt64 ||
    typeof name !== 'string' ||
    name.length === 0 ||
    name.length > 100 ||
    typeof unit_value_cents !== 'number' ||
    !Number.isSafeInteger(unit_value_cents) ||
    unit_value_cents < 0 ||
    active !== true ||
    typeof sort_order !== 'number' ||
    !Number.isSafeInteger(sort_order) ||
    sort_order < 1
  ) {
    throw new Error('Invalid packaging type');
  }
  return { id, name, unitValueCents: unit_value_cents, sortOrder: sort_order };
}

/** Valide aussi l'ordre serveur afin que l'UI ne masque pas une réponse incohérente par un tri local. */
export function mapAdminPackagingTypes(value: unknown): readonly AdminPackagingType[] {
  if (!isRecord(value) || !Array.isArray(value['items'])) {
    throw new Error('Invalid packaging types response');
  }
  const items = value['items'].map(mapType);
  for (let index = 1; index < items.length; index++) {
    const previous = items[index - 1];
    const current = items[index];
    if (current.sortOrder < previous.sortOrder || (current.sortOrder === previous.sortOrder && BigInt(current.id) <= BigInt(previous.id))) {
      throw new Error('Invalid packaging type order');
    }
  }
  return items;
}
