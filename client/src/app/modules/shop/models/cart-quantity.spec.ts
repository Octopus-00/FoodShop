import { parseCartQuantity } from './cart-quantity';

describe('cart quantity', () => {
  it('parses mass and volume quantities into exact milli-units', () => {
    expect(parseCartQuantity('1', 'KG')).toEqual({ canonical: '1', milliUnits: 1000n });
    expect(parseCartQuantity('2.5', 'L')).toEqual({ canonical: '2.5', milliUnits: 2500n });
    expect(parseCartQuantity('2.375', 'ML')).toEqual({ canonical: '2.375', milliUnits: 2375n });
    expect(parseCartQuantity('0002.050', 'G')).toEqual({ canonical: '2.05', milliUnits: 2050n });
  });

  it('keeps countable units integral and rejects unsafe syntax or bounds', () => {
    expect(parseCartQuantity('2.000', 'PIECE')).toEqual({ canonical: '2', milliUnits: 2000n });
    for (const value of ['2.5', '1.0001', ' 1', '1 ', '-1', '+1', '1e3', '1000000000']) {
      expect(parseCartQuantity(value, 'PIECE')).toBeNull();
    }
  });
});
