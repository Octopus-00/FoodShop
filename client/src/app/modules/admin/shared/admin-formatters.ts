export function formatAdminCHF(cents: string): string {
  const value = BigInt(cents);
  return `${value / 100n}.${(value % 100n).toString().padStart(2, '0')} CHF`;
}
export function formatAdminCashRounding(cents: string): string {
  const value = BigInt(cents);
  const absolute = value < 0n ? -value : value;
  const sign = value > 0n ? '+' : value < 0n ? '-' : '';
  return `${sign}${absolute / 100n}.${(absolute % 100n).toString().padStart(2, '0')} CHF`;
}
export function adminStatusLabel(status: string): string {
  return (
    (
      {
        PENDING: 'À traiter',
        VALIDATED: 'Validée',
        PREPARATION: 'En préparation',
        DELIVERY: 'En livraison',
        DELIVERED: 'Livrée',
        CANCELLED: 'Annulée',
      } as Record<string, string>
    )[status] ?? status
  );
}
export function adminPaymentLabel(modeValue: string, statusValue: string, orderStatus?: string): string {
  if (orderStatus === 'CANCELLED') return 'Sans paiement — commande annulée';
  const mode =
    modeValue === 'INVOICE' ? 'Facture' : modeValue === 'DELIVERY' ? 'À la livraison' : modeValue;
  const status =
    statusValue === 'PENDING'
      ? 'en attente'
      : statusValue === 'PAID'
        ? 'payé'
        : statusValue === 'OVERDUE'
          ? 'en retard'
          : statusValue;
  return `${mode} · ${status}`;
}
