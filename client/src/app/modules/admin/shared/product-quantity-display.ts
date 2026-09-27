const exactProductQuantity = /^\d{1,9}(?:\.\d{1,3})?$/;
// Les unités discrètes pilotent uniquement la présentation du singulier/pluriel.
const discreteProductUnits = new Set(['PIECE', 'BOUTEILLE', 'COLIS']);

// Compacte uniquement l'affichage. La quantité reste une chaîne décimale exacte.
export function compactProductQuantity(value: string): string {
  if (!exactProductQuantity.test(value) || !value.includes('.')) return value;

  const [integer, fraction] = value.split('.');
  const compactFraction = fraction.replace(/0+$/, '');
  return compactFraction === '' ? integer : `${integer}.${compactFraction}`;
}

/** Associe quantité et unité pour tous les écrans Admin sans modifier la chaîne métier reçue. */
export function formatProductQuantity(value: string, unit: string): string {
  const quantity = measuredProductQuantity(value, unit);
  return `${quantity} ${productUnitLabel(quantity, unit)}`;
}

// Une mesure strictement inférieure à un conserve son zéro décimal ; les zéros finaux restent seulement visuels.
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
