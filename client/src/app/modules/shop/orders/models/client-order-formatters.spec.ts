import { clientCashRounding, clientMoney, clientOrderStatusLabel, clientPaymentLabel, clientQuantity, publicOrderEventLabel } from './client-order-formatters';

describe('client order formatters', () => {
  it('formats exact cents without floating point', () => {
    expect([clientMoney('1'), clientMoney('450'), clientMoney('6551')]).toEqual(['CHF 0.01', 'CHF 4.50', 'CHF 65.51']);
  });
  it('formats exact quantities without parsing them as numbers', () => {
    expect(['2.000', '2.500', '0.125'].map(clientQuantity)).toEqual(['2', '2.5', '0.125']);
  });
  it('formats signed cash rounding without floating point', () => {
    expect(['2', '-2', '0'].map(clientCashRounding)).toEqual(['+0.02 CHF', '-0.02 CHF', '0.00 CHF']);
  });
  it('uses client labels and neutralizes cancelled payment', () => {
    expect(clientOrderStatusLabel('PENDING')).toBe('Commande reçue');
    expect(clientPaymentLabel('DELIVERY', 'PENDING', 'PENDING')).toBe('À la livraison · en attente');
    expect(clientPaymentLabel('INVOICE', 'PENDING', 'CANCELLED')).toBe('Sans paiement — commande annulée');
    expect(publicOrderEventLabel('DELIVERY_STARTED')).toBe('Livraison commencée');
  });
});
