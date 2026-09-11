const exactProductQuantity = /^\d{1,9}(?:\.\d{1,3})?$/;

// Compacte uniquement l'affichage. La quantité reste une chaîne décimale exacte.
export function compactProductQuantity(value: string): string {
  if (!exactProductQuantity.test(value) || !value.includes('.')) return value;

  const [integer, fraction] = value.split('.');
  const compactFraction = fraction.replace(/0+$/, '');
  return compactFraction === '' ? integer : `${integer}.${compactFraction}`;
}
