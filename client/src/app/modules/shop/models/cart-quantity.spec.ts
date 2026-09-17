import { parseCartQuantity } from './cart-quantity';

describe('cart quantity', () => {
  it('parses integer package counts for the four PACKAGE_V2 units', () => {
    for (const unit of ['KG', 'PIECE', 'COLIS', 'BOUTEILLE'] as const) {
      expect(parseCartQuantity('0002', unit)).toEqual({ canonical: '2', milliUnits: 2000n });
    }
  });

  it('rejects fractions, legacy units, unsafe syntax and bounds', () => {
    for (const value of ['0.5', '1.5', '2.25', ' 1', '1 ', '-1', '+1', '1e3', '1000000000']) {
      expect(parseCartQuantity(value, 'PIECE')).toBeNull();
    }
    for (const unit of ['G', 'L', 'ML'] as const) {
      expect(parseCartQuantity('2', unit)).toBeNull();
    }
  });
});
