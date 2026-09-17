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

  it('prices countable PACKAGE_V2 units as integer quantities', () => {
    expect(lineNetCents(line('1', 400, '3', 'PIECE'))).toBe(1200n);
    expect(lineNetCents(line('2', 2500, '2', 'COLIS'))).toBe(5000n);
    expect(lineNetCents(line('3', 350, '6', 'BOUTEILLE'))).toBe(2100n);
  });

  it('prices KG as package count times package weight times price per kg', () => {
    const garlic = line('1', 3500, '2', 'KG', '1.500');
    expect(lineNetExactMilliCents(garlic)).toBe(10_500_000n);
    expect(lineNetCents(garlic)).toBe(10_500n);
    expect(cartNetCents([garlic])).toBe(10_500n);
  });

  it('returns zero for an empty cart and aligns the Individual minimum boundaries', () => {
    expect(cartNetCents([])).toBe(0n);
    expect(cartNetCents([line('1', 3997, '1')])).toBe(3995n);
    expect(cartNetCents([line('1', 3998, '1')])).toBe(4000n);
    expect(cartNetCents([line('1', 3999, '1')])).toBe(4000n);
    expect(cartNetCents([line('1', 4000, '1')])).toBe(4000n);
  });
});

function line(
  productId: string,
  effectiveNetCents: number,
  quantity: string,
  unit: CartLine['unit'] = 'KG',
  weightKg: string | null = unit === 'KG' ? '1.000' : null,
): CartLine {
  return {
    productId,
    reference: `REF-${productId}`,
    name: `Produit ${productId}`,
    unit,
    weightKg,
    quantity,
    imageUrl: '',
    effectiveNetCents,
    effectiveGrossCents: effectiveNetCents,
    isPromotional: true,
  };
}
