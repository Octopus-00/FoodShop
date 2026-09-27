// Les bornes de recherche sont des dates civiles Europe/Zurich, pas des instants UTC.
export type AdminOrdersPeriod = 'today' | '7d' | '30d' | 'year' | 'custom' | 'all';

export interface CivilDateRange {
  readonly from: string;
  readonly to: string;
}

const ZURICH = 'Europe/Zurich';

export function zurichToday(now: Date = new Date()): string {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: ZURICH,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(now);
  const value = (type: string): string => parts.find((part) => part.type === type)?.value ?? '';
  return `${value('year')}-${value('month')}-${value('day')}`;
}

export function isCivilDate(value: string): boolean {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (match === null) return false;
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  if (year < 1 || month < 1 || month > 12 || day < 1) return false;
  const date = new Date(0);
  date.setUTCFullYear(year, month - 1, day);
  return date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day;
}

export function shiftCivilDate(value: string, days: number): string {
  if (!isCivilDate(value)) throw new TypeError('Invalid civil date');
  const [year, month, day] = value.split('-').map(Number);
  const date = new Date(0);
  date.setUTCFullYear(year, month - 1, day + days);
  return `${date.getUTCFullYear().toString().padStart(4, '0')}-${(date.getUTCMonth() + 1)
    .toString()
    .padStart(2, '0')}-${date.getUTCDate().toString().padStart(2, '0')}`;
}

export function periodRange(period: AdminOrdersPeriod, today: string): CivilDateRange | null {
  switch (period) {
    case 'today': return { from: today, to: today };
    case '7d': return { from: shiftCivilDate(today, -6), to: today };
    case '30d': return { from: shiftCivilDate(today, -29), to: today };
    case 'year': return { from: `${today.slice(0, 4)}-01-01`, to: today };
    case 'custom':
    case 'all': return null;
  }
}

export function formatZurichTimestamp(value: Date): string {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: ZURICH,
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(value);
  const part = (type: string): string => parts.find((item) => item.type === type)?.value ?? '';
  return `${part('day')}.${part('month')}.${part('year')} ${part('hour')}:${part('minute')}`;
}
