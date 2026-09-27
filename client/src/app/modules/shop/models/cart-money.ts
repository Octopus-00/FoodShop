import { CartLine } from './cart.models';
import { parseCartQuantity } from './cart-quantity';
import { packageWeightMilliKg } from './package-v2';

const MILLI_CENTS_PER_CENT = 1000n;
const MILLI_CENTS_PER_FIVE_CENTS = 5000n;

// Les milli-centimes et bigint préservent les produits quantité × poids × prix avant arrondi,
// sans introduire les approximations binaires d'un calcul monétaire en nombres flottants.
export function lineNetExactMilliCents(line: CartLine): bigint {
  const quantity = parseCartQuantity(line.quantity, line.unit);
  if (quantity === null || quantity.milliUnits === 0n) {
    throw new TypeError('cart line quantity is invalid');
  }
  if (line.unit === 'KG') {
    const weight = packageWeightMilliKg(line.weightKg);
    if (weight === null) throw new TypeError('cart line package weight is invalid');
    return (BigInt(line.effectiveNetCents) * quantity.milliUnits * weight) / 1000n;
  }
  return BigInt(line.effectiveNetCents) * quantity.milliUnits;
}

export function roundExactToCents(exactMilliCents: bigint): bigint {
  return (exactMilliCents + 500n) / MILLI_CENTS_PER_CENT;
}

export function roundExactToFiveCents(exactMilliCents: bigint): bigint {
  return ((exactMilliCents + 2500n) / MILLI_CENTS_PER_FIVE_CENTS) * 5n;
}

export function lineNetCents(line: CartLine): bigint {
  return roundExactToCents(lineNetExactMilliCents(line));
}

export function cartNetExactMilliCents(lines: readonly CartLine[]): bigint {
  return lines.reduce((total, line) => total + lineNetExactMilliCents(line), 0n);
}

export function cartNetCents(lines: readonly CartLine[]): bigint {
  // Ce total sert à l'UX du panier ; Checkout recalcule et renvoie les montants définitifs.
  return roundExactToFiveCents(cartNetExactMilliCents(lines));
}
