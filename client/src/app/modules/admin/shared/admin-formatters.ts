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

export function adminClaimReasonLabel(reason: string): string {
  return ({ MISSING_PRODUCT: 'Produit manquant', WRONG_PRODUCT: 'Produit incorrect',
    QUALITY_PROBLEM: 'Problème de qualité', WEIGHT_PROBLEM: 'Problème de poids',
    DAMAGED_PRODUCT: 'Produit endommagé', OTHER: 'Autre' } as Record<string, string>)[reason] ?? reason;
}
export function adminClaimStatusLabel(status: string): string {
  return ({ OPEN: 'Ouverte', ACCEPTED: 'Acceptée', REFUSED: 'Refusée' } as Record<string, string>)[status] ?? status;
}
export function adminClaimEventLabel(event: string): string {
  return ({ CREATED: 'Réclamation créée', ACCEPTED: 'Réclamation acceptée', REFUSED: 'Réclamation refusée' } as Record<string, string>)[event] ?? event;
}
export function adminClaimOutcomeLabel(outcome: string): string {
  return ({ CREDIT_NOTE: 'Avoir', REPLACEMENT: 'Remplacement' } as Record<string, string>)[outcome] ?? outcome;
}
export function adminReplacementStatusLabel(status: string): string {
  return ({ PENDING: 'À préparer', PREPARED: 'Préparé', DELIVERED: 'Livré' } as Record<string, string>)[status] ?? status;
}
export function adminReplacementEventLabel(event: string): string {
  return ({ CREATED: 'Remplacement créé', PREPARED: 'Remplacement préparé', DELIVERED: 'Remplacement livré' } as Record<string, string>)[event] ?? event;
}
