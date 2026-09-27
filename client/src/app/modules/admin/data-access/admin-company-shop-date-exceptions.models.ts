// Une date civile porte zéro ou plusieurs plages HH:MM qui remplacent le planning de ce jour précis.
export interface CompanyShopExceptionRange { start: string; end: string; }
export interface CompanyShopDateException {
  id: string;
  exceptionDate: string;
  reason: string | null;
  ranges: CompanyShopExceptionRange[];
  createdAt: string;
  updatedAt: string;
}
export interface CompanyShopDateExceptionList { items: CompanyShopDateException[]; }
export interface CreateCompanyShopDateExceptionRequest { exception_date: string; reason: string | null; ranges: CompanyShopExceptionRange[]; }
export interface UpdateCompanyShopDateExceptionRequest extends CreateCompanyShopDateExceptionRequest { expected_updated_at: string; }

export function mapCompanyShopDateExceptionList(value: unknown): CompanyShopDateExceptionList {
  const root = exactObject(value, ['items']);
  if (!Array.isArray(root['items'])) throw new Error('Invalid company shop exception list');
  const items = root['items'].map(mapCompanyShopDateException);
  for (let index = 1; index < items.length; index++) {
    const previous = items[index - 1]; const current = items[index];
    if (previous.exceptionDate > current.exceptionDate || (previous.exceptionDate === current.exceptionDate && compareIDs(previous.id, current.id) >= 0)) throw new Error('Invalid company shop exception order');
  }
  return { items };
}

/** Vérifie dates, valeurs nullables et collection de plages à la frontière de l'API. */
export function mapCompanyShopDateException(value: unknown): CompanyShopDateException {
  const root = exactObject(value, ['id', 'exception_date', 'reason', 'ranges', 'created_at', 'updated_at']);
  if (!isCanonicalID(root['id']) || !isCivilDate(root['exception_date']) || (root['reason'] !== null && (typeof root['reason'] !== 'string' || root['reason'].trim() !== root['reason'] || [...root['reason']].length > 500)) || !Array.isArray(root['ranges']) || typeof root['created_at'] !== 'string' || !isRFC3339(root['created_at']) || typeof root['updated_at'] !== 'string' || !isRFC3339(root['updated_at'])) throw new Error('Invalid company shop exception');
  const ranges = root['ranges'].map(mapRange);
  if (ranges.length > 16 || rangeValidation(ranges) !== null) throw new Error('Invalid company shop exception ranges');
  for (let index = 1; index < ranges.length; index++) {
    if (ranges[index - 1].start > ranges[index].start || (ranges[index - 1].start === ranges[index].start && ranges[index - 1].end >= ranges[index].end)) throw new Error('Invalid company shop exception range order');
  }
  return { id: root['id'], exceptionDate: root['exception_date'], reason: root['reason'], ranges, createdAt: root['created_at'], updatedAt: root['updated_at'] };
}

export function companyShopExceptionValidation(date: string, reason: string, ranges: CompanyShopExceptionRange[]): string | null {
  if (!isCivilDate(date)) return 'Saisissez une date valide au format AAAA-MM-JJ.';
  if ([...reason.trim()].length > 500) return 'Le motif ne peut pas dépasser 500 caractères.';
  if (ranges.length > 16) return 'Une exception ne peut pas contenir plus de 16 plages.';
  return rangeValidation(ranges);
}

export function normalizedCompanyShopReason(value: string): string | null { const trimmed = value.trim(); return trimmed === '' ? null : trimmed; }
export function sortedCompanyShopRanges(ranges: CompanyShopExceptionRange[]): CompanyShopExceptionRange[] { return ranges.map((range) => ({ ...range })).sort((left, right) => left.start.localeCompare(right.start) || left.end.localeCompare(right.end)); }

function mapRange(value: unknown): CompanyShopExceptionRange {
  const root = exactObject(value, ['start', 'end']);
  if (typeof root['start'] !== 'string' || typeof root['end'] !== 'string') throw new Error('Invalid range');
  return { start: root['start'], end: root['end'] };
}
function rangeValidation(input: CompanyShopExceptionRange[]): string | null {
  const ranges = sortedCompanyShopRanges(input); let previousEnd = '';
  for (const range of ranges) {
    if (!isTime(range.start, false) || !isTime(range.end, true) || range.start >= range.end) return 'Chaque plage doit utiliser HH:MM avec un début strictement antérieur à la fin.';
    if (previousEnd !== '' && range.start <= previousEnd) return 'Les plages ne peuvent ni se chevaucher ni se toucher.';
    previousEnd = range.end;
  }
  return null;
}
function exactObject(value: unknown, keys: string[]): Record<string, unknown> { if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error('Invalid object'); const record = value as Record<string, unknown>; const actual = Object.keys(record).sort(); const expected = [...keys].sort(); if (actual.length !== expected.length || actual.some((key, index) => key !== expected[index])) throw new Error('Invalid keys'); return record; }
function isCanonicalID(value: unknown): value is string { return typeof value === 'string' && /^[1-9][0-9]*$/.test(value) && BigInt(value) <= 9223372036854775807n; }
function compareIDs(left: string, right: string): number { return left.length === right.length ? left.localeCompare(right) : left.length - right.length; }
function isCivilDate(value: unknown): value is string { if (typeof value !== 'string' || !/^[0-9]{4}-[0-9]{2}-[0-9]{2}$/.test(value)) return false; const year = +(value.slice(0, 4)); const month = +(value.slice(5, 7)); const day = +(value.slice(8, 10)); const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0); const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]; return year >= 1 && month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1]; }
function isTime(value: string, allow24: boolean): boolean { if (!/^[0-9]{2}:[0-9]{2}$/.test(value)) return false; if (allow24 && value === '24:00') return true; return value.slice(0, 2) <= '23' && value.slice(3) <= '59'; }
function isRFC3339(value: string): boolean { return /^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]+)?(?:Z|[+-][0-9]{2}:[0-9]{2})$/.test(value) && !Number.isNaN(Date.parse(value)); }
