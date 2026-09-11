import {
  ClientOrderStatus,
  ClientPaymentMode,
  ClientPaymentStatus,
  PublicOrderEventType,
} from './client-orders.models';
import { formatBigIntCHF } from '../../models/shop-formatters';

export function clientOrderStatusLabel(status: ClientOrderStatus): string {
  return {
    PENDING: 'Commande reçue', VALIDATED: 'Commande validée', PREPARATION: 'En préparation',
    DELIVERY: 'En livraison', DELIVERED: 'Livrée', CANCELLED: 'Annulée',
  }[status];
}

export function clientPaymentLabel(mode: ClientPaymentMode, status: ClientPaymentStatus, orderStatus: ClientOrderStatus): string {
  if (orderStatus === 'CANCELLED') return 'Sans paiement — commande annulée';
  const modeLabel = mode === 'INVOICE' ? 'Facture' : 'À la livraison';
  const statusLabel = status === 'PENDING' ? 'en attente' : status === 'PAID' ? 'payé' : 'en retard';
  return `${modeLabel} · ${statusLabel}`;
}

export function publicOrderEventLabel(event: PublicOrderEventType): string {
  return {
    CREATED: 'Commande reçue', VALIDATED: 'Commande validée', PREPARATION_STARTED: 'Préparation commencée',
    DELIVERY_STARTED: 'Livraison commencée', DELIVERED: 'Commande livrée', CANCELLED: 'Commande annulée',
  }[event];
}

export function clientMoney(cents: string): string { return formatBigIntCHF(BigInt(cents)); }

export function clientCashRounding(cents: string): string {
  const value = BigInt(cents);
  const absolute = value < 0n ? -value : value;
  const sign = value > 0n ? '+' : value < 0n ? '-' : '';
  const francs = absolute / 100n;
  const centimes = (absolute % 100n).toString().padStart(2, '0');
  return `${sign}${francs}.${centimes} CHF`;
}

export function clientQuantity(value: string): string {
  const [whole, fraction = ''] = value.split('.');
  const trimmed = fraction.replace(/0+$/, '');
  return trimmed === '' ? whole : `${whole}.${trimmed}`;
}
