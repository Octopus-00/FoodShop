// La semaine ISO forme la règle régulière ; les exceptions datées sont modélisées séparément.
export type DeliveryDayNumber = 1 | 2 | 3 | 4 | 5 | 6 | 7;

export interface DeliveryDay {
  dayOfWeek: DeliveryDayNumber;
  active: boolean;
}

export interface DeliveryDaysConfiguration {
  version: string;
  days: DeliveryDay[];
}

export interface UpdateDeliveryDaysRequest {
  expected_version: string;
  days: Array<{ day_of_week: DeliveryDayNumber; active: boolean }>;
}

/** Valide à l'exécution la collection complète et sa version de concurrence. */
export function mapDeliveryDays(value: unknown): DeliveryDaysConfiguration {
  const root = exactObject(value, ['version', 'days']);
  if (
    typeof root['version'] !== 'string' ||
    root['version'].length === 0 ||
    !Array.isArray(root['days']) ||
    root['days'].length !== 7
  ) {
    throw new Error('Invalid delivery days');
  }
  const seen = new Set<number>();
  const days = root['days'].map((value, index) => {
    const day = exactObject(value, ['day_of_week', 'active']);
    const number = day['day_of_week'];
    if (
      typeof number !== 'number' ||
      !Number.isInteger(number) ||
      number < 1 ||
      number > 7 ||
      seen.has(number) ||
      number !== index + 1 ||
      typeof day['active'] !== 'boolean'
    ) {
      throw new Error('Invalid delivery day');
    }
    seen.add(number);
    return { dayOfWeek: number as DeliveryDayNumber, active: day['active'] };
  });
  return { version: root['version'], days };
}

export function deliveryDaysValidationError(days: DeliveryDay[]): string | null {
  if (
    days.length !== 7 ||
    days.some((day, index) => day.dayOfWeek !== index + 1)
  ) {
    return 'La configuration doit contenir exactement les sept jours.';
  }
  if (!days.some((day) => day.active)) {
    return 'Sélectionnez au moins un jour de livraison.';
  }
  return null;
}

function exactObject(value: unknown, keys: string[]): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('Invalid object');
  }
  const record = value as Record<string, unknown>;
  const actual = Object.keys(record).sort();
  const expected = [...keys].sort();
  if (
    actual.length !== expected.length ||
    actual.some((key, index) => key !== expected[index])
  ) {
    throw new Error('Invalid keys');
  }
  return record;
}
