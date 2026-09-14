import { formatBigIntCHF } from './shop-formatters';

describe('formatBigIntCHF', () => {
  for (const scenario of [
    { cents: 0n, expected: 'CHF 0.00' },
    { cents: 1n, expected: 'CHF 0.01' },
    { cents: 105n, expected: 'CHF 1.05' },
    { cents: 12345n, expected: 'CHF 123.45' },
    { cents: 1234567n, expected: "CHF 12'345.67" },
    { cents: 900719925474099312345n, expected: "CHF 9'007'199'254'740'993'123.45" },
  ]) {
    it(`formats ${scenario.cents} cents without losing precision`, () => {
      expect(formatBigIntCHF(scenario.cents)).toBe(scenario.expected);
    });
  }
});
