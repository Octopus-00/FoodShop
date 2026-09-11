import {
  cartNetCents,
  lineNetCents,
  lineNetExactMilliCents,
  roundExactToFiveCents,
} from './cart-money';
import { CartLine } from './cart.models';

describe('cart money', () => {
  for (const test of [
    [17_370_000n, 17370n],
    [17_371_000n, 17370n],
    [17_372_000n, 17370n],
    [17_373_000n, 17375n],
    [17_374_000n, 17375n],
    [17_375_000n, 17375n],
    [17_376_000n, 17375n],
    [17_377_000n, 17375n],
    [17_378_000n, 17380n],
    [17_379_000n, 17380n],
  ] as const) {
    it(`mirrors backend cash rounding for ${test[0]} milli-cents`, () => {
      expect(roundExactToFiveCents(test[0])).toBe(test[1]);
    });
  }

  it('keeps line rounding at one cent before the single cart cash rounding', () => {
    const lines = [line('1', 8686, '1'), line('2', 8686, '1')];
    expect(lines.map(lineNetCents)).toEqual([8686n, 8686n]);
    expect(cartNetCents(lines)).toBe(17370n);
  });

  it('rounds 173.74 to 173.75 and 173.72 to 173.70', () => {
    expect(cartNetCents([line('1', 17374, '1')])).toBe(17375n);
    expect(cartNetCents([line('1', 17372, '1')])).toBe(17370n);
  });

  it('uses the effective promotional HT price and supports decimal quantities exactly', () => {
    const promotional = line('1', 1200, '2.375');
    expect(lineNetExactMilliCents(promotional)).toBe(2_850_000n);
    expect(lineNetCents(promotional)).toBe(2850n);
    expect(cartNetCents([promotional])).toBe(2850n);
  });

  it('rounds a decimal-quantity line to cents without applying cash rounding per line', () => {
    const fractionalCent = line('1', 1, '2.5');
    expect(lineNetExactMilliCents(fractionalCent)).toBe(2500n);
    expect(lineNetCents(fractionalCent)).toBe(3n);
    expect(cartNetCents([fractionalCent])).toBe(5n);
  });

  it('returns zero for an empty cart and aligns the Individual minimum boundaries', () => {
    expect(cartNetCents([])).toBe(0n);
    expect(cartNetCents([line('1', 3997, '1')])).toBe(3995n);
    expect(cartNetCents([line('1', 3998, '1')])).toBe(4000n);
    expect(cartNetCents([line('1', 3999, '1')])).toBe(4000n);
    expect(cartNetCents([line('1', 4000, '1')])).toBe(4000n);
  });
});

function line(productId: string, effectiveNetCents: number, quantity: string): CartLine {
  return {
    productId,
    reference: `REF-${productId}`,
    name: `Produit ${productId}`,
    unit: 'KG',
    quantity,
    imageUrl: '',
    effectiveNetCents,
    effectiveGrossCents: effectiveNetCents,
    isPromotional: true,
  };
}
