import { formatZurichTimestamp, isCivilDate, periodRange, shiftCivilDate, zurichToday } from './admin-orders-date';

describe('Admin Orders Zurich civil dates', () => {
  it('gets the Zurich day independently of the browser timezone', () => {
    expect(zurichToday(new Date('2026-03-28T23:30:00Z'))).toBe('2026-03-29');
    expect(zurichToday(new Date('2026-10-24T22:30:00Z'))).toBe('2026-10-25');
  });

  it('calculates calendar days over month, year, leap and DST boundaries', () => {
    expect(shiftCivilDate('2026-04-01', -1)).toBe('2026-03-31');
    expect(shiftCivilDate('2027-01-01', -1)).toBe('2026-12-31');
    expect(shiftCivilDate('2024-03-01', -1)).toBe('2024-02-29');
    expect(shiftCivilDate('2026-03-29', -6)).toBe('2026-03-23');
    expect(shiftCivilDate('2026-10-25', -29)).toBe('2026-09-26');
    expect(isCivilDate('2026-02-29')).toBeFalse();
    expect(isCivilDate('2024-02-29')).toBeTrue();
  });

  it('produces the prescribed inclusive preset bounds', () => {
    expect(periodRange('today', '2026-09-19')).toEqual({ from: '2026-09-19', to: '2026-09-19' });
    expect(periodRange('7d', '2026-09-19')).toEqual({ from: '2026-09-13', to: '2026-09-19' });
    expect(periodRange('30d', '2026-09-19')).toEqual({ from: '2026-08-21', to: '2026-09-19' });
    expect(periodRange('year', '2026-09-19')).toEqual({ from: '2026-01-01', to: '2026-09-19' });
    expect(periodRange('all', '2026-09-19')).toBeNull();
  });

  it('formats timestamps in Zurich on both sides of DST', () => {
    expect(formatZurichTimestamp(new Date('2026-03-29T00:30:00Z'))).toBe('29.03.2026 01:30');
    expect(formatZurichTimestamp(new Date('2026-03-29T01:30:00Z'))).toBe('29.03.2026 03:30');
    expect(formatZurichTimestamp(new Date('2026-10-25T00:30:00Z'))).toBe('25.10.2026 02:30');
    expect(formatZurichTimestamp(new Date('2026-10-25T02:30:00Z'))).toBe('25.10.2026 03:30');
  });
});
