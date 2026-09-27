const exactProductQuantity = /^\d{1,9}(?:\.\d{1,3})?$/;
const discreteProductUnits = new Set(['PIECE', 'BOUTEILLE', 'COLIS']);

// Compacte uniquement l'affichage. La quantité reste une chaîne décimale exacte.
export function compactProductQuantity(value: string): string {
  if (!exactProductQuantity.test(value) || !value.includes('.')) return value;

  const [integer, fraction] = value.split('.');
  const compactFraction = fraction.replace(/0+$/, '');
  return compactFraction === '' ? integer : `${integer}.${compactFraction}`;
}

export function formatProductQuantity(value: string, unit: string): string {
  const quantity = measuredProductQuantity(value, unit);
  return `${quantity} ${productUnitLabel(quantity, unit)}`;
}

function measuredProductQuantity(value: string, unit: string): string {
  if (
    !discreteProductUnits.has(unit) &&
    exactProductQuantity.test(value) &&
    /^0\.(?!0+$)\d{1,3}$/.test(value)
  ) {
    return value;
  }
  return compactProductQuantity(value);
}

function productUnitLabel(quantity: string, unit: string): string {
  const plural = quantity !== '0' && quantity !== '1';
  if (unit === 'PIECE') return plural ? 'PIECES' : 'PIECE';
  if (unit === 'BOUTEILLE') return plural ? 'BOUTEILLES' : 'BOUTEILLE';
  return unit;
}
