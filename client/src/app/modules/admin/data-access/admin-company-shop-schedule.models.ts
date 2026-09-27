// Les plages HH:MM sont groupées par jour ISO ; la timezone est fournie par la configuration serveur.
export type ShopDayNumber = 1 | 2 | 3 | 4 | 5 | 6 | 7;

export interface ShopTimeRange { start: string; end: string }
export interface ShopScheduleDay { dayOfWeek: ShopDayNumber; ranges: ShopTimeRange[] }
export interface CompanyShopSchedule { timezone: string; version: string; days: ShopScheduleDay[] }
export interface UpdateCompanyShopScheduleRequest {
  expected_version: string;
  days: Array<{ day_of_week: ShopDayNumber; ranges: ShopTimeRange[] }>;
}

const timePattern = /^([01]\d|2[0-3]):[0-5]\d$/;

/** Valide la réponse puis produit une copie éditable des jours et plages. */
export function mapCompanyShopSchedule(value: unknown): CompanyShopSchedule {
  const root = exactObject(value, ['timezone', 'version', 'days']);
  if (typeof root['timezone'] !== 'string' || root['timezone'].length === 0 || typeof root['version'] !== 'string' || root['version'].length === 0 || !Array.isArray(root['days']) || root['days'].length !== 7) throw new Error('Invalid schedule');
  const seen = new Set<number>();
  const days = root['days'].map((value) => {
    const day = exactObject(value, ['day_of_week', 'ranges']);
    const number = day['day_of_week'];
    if (!Number.isInteger(number) || typeof number !== 'number' || number < 1 || number > 7 || seen.has(number) || !Array.isArray(day['ranges'])) throw new Error('Invalid schedule day');
    seen.add(number);
    const ranges = day['ranges'].map((value) => {
      const range = exactObject(value, ['start', 'end']);
      if (typeof range['start'] !== 'string' || typeof range['end'] !== 'string' || !validTime(range['start'], false) || !validTime(range['end'], true)) throw new Error('Invalid schedule range');
      return { start: range['start'], end: range['end'] };
    });
    validateRanges(ranges);
    return { dayOfWeek: number as ShopDayNumber, ranges };
  }).sort((left, right) => left.dayOfWeek - right.dayOfWeek);
  if (days.some((day, index) => day.dayOfWeek !== index + 1)) throw new Error('Invalid schedule days');
  return { timezone: root['timezone'], version: root['version'], days };
}

export function scheduleValidationError(days: ShopScheduleDay[]): string | null {
  if (days.length !== 7 || days.some((day, index) => day.dayOfWeek !== index + 1)) return 'Le planning doit contenir exactement les sept jours.';
  try { for (const day of days) validateRanges(day.ranges); } catch (failure) { return failure instanceof Error ? failure.message : 'Horaires invalides.'; }
  return null;
}

function validateRanges(ranges: ShopTimeRange[]): void {
  let previousEnd = -1;
  for (const range of ranges) {
    if (!validTime(range.start, false) || !validTime(range.end, true)) throw new Error('Utilisez le format HH:MM. Le début ne peut pas être 24:00.');
    const start = minutes(range.start); const end = minutes(range.end);
    if (start >= end) throw new Error('La fin doit être postérieure au début, sans traverser minuit.');
    if (start === previousEnd) throw new Error('Fusionnez les plages adjacentes en une seule plage.');
    if (start < previousEnd) throw new Error('Les plages ne doivent pas se chevaucher.');
    previousEnd = end;
  }
}

function validTime(value: string, end: boolean): boolean { return timePattern.test(value) || (end && value === '24:00'); }
function minutes(value: string): number { const [hour, minute] = value.split(':').map(Number); return hour * 60 + minute; }
function exactObject(value: unknown, keys: string[]): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error('Invalid object');
  const record = value as Record<string, unknown>; const actual = Object.keys(record).sort(); const expected = [...keys].sort();
  if (actual.length !== expected.length || actual.some((key, index) => key !== expected[index])) throw new Error('Invalid keys');
  return record;
}
