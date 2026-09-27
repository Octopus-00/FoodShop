import { compactProductQuantity, formatProductQuantity } from './product-quantity-display';

describe('compactProductQuantity', () => {
  it('removes only unnecessary decimal zeroes', () => {
    expect(compactProductQuantity('0.000')).toBe('0');
    expect(compactProductQuantity('1.000')).toBe('1');
    expect(compactProductQuantity('5.000')).toBe('5');
    expect(compactProductQuantity('10.000')).toBe('10');
    expect(compactProductQuantity('1000.000')).toBe('1000');
    expect(compactProductQuantity('2.500')).toBe('2.5');
    expect(compactProductQuantity('2.050')).toBe('2.05');
    expect(compactProductQuantity('2.125')).toBe('2.125');
    expect(compactProductQuantity('0.125')).toBe('0.125');
  });

  it('does not reinterpret an invalid quantity', () => {
    for (const value of ['2.0000', '2e3', '-1.000', 'invalid']) {
      expect(compactProductQuantity(value)).toBe(value);
    }
  });
});

describe('formatProductQuantity', () => {
  it('formats discrete units as whole quantities with their appropriate plural', () => {
    for (const [value, unit, expected] of [
      ['0.000', 'PIECE', '0 PIECE'],
      ['1.000', 'PIECE', '1 PIECE'],
      ['10.000', 'PIECE', '10 PIECES'],
      ['1.000', 'BOUTEILLE', '1 BOUTEILLE'],
      ['2.000', 'BOUTEILLE', '2 BOUTEILLES'],
      ['1.000', 'COLIS', '1 COLIS'],
      ['5.000', 'COLIS', '5 COLIS'],
    ]) {
      expect(formatProductQuantity(value, unit)).toBe(expected);
    }
  });

  it('keeps useful measured-unit precision without systematic decimal zeroes', () => {
    for (const [value, unit, expected] of [
      ['1.000', 'KG', '1 KG'],
      ['1.500', 'KG', '1.5 KG'],
      ['0.250', 'KG', '0.250 KG'],
      ['1.000', 'L', '1 L'],
      ['1.250', 'L', '1.25 L'],
    ]) {
      expect(formatProductQuantity(value, unit)).toBe(expected);
    }
  });
});
