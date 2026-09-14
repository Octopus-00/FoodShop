import { compactProductQuantity } from './product-quantity-display';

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
