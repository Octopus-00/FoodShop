import { formatCivilDate } from './civil-date';

describe('formatCivilDate', () => {
  it('formats canonical civil dates without creating an instant', () => {
    expect(['2026-09-17', '2026-01-01', '2026-12-31', '2024-02-29'].map(formatCivilDate)).toEqual([
      '17.09.2026',
      '01.01.2026',
      '31.12.2026',
      '29.02.2024',
    ]);
  });

  it('applies the Gregorian century and 400-year leap rules', () => {
    expect(formatCivilDate('2000-02-29')).toBe('29.02.2000');
    expect(() => formatCivilDate('1900-02-29')).toThrowError(TypeError);
  });

  it('rejects invalid calendars and non-canonical formats', () => {
    for (const invalid of [
      '2026-02-29',
      '2026-02-30',
      '2026-13-01',
      '2026-01-32',
      '17.09.2026',
      '2026/09/17',
      '2026-9-17',
      'text',
      '',
    ]) {
      expect(() => formatCivilDate(invalid)).toThrowError(TypeError);
    }
  });
});
