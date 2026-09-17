import { clientCashRounding, clientLinePrice, clientLineQuantity, clientMoney, clientOrderStatusLabel, clientPackageWeight, clientPaymentLabel, clientQuantity, clientTotalWeight, publicOrderEventLabel } from './client-order-formatters';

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

describe('client line snapshot formatters', () => {
  const packageKg = { pricingModel: 'PACKAGE_V2', productUnit: 'KG', quantity: '2.000', unitPriceCents: '3500', packageWeightKg: '1.500' } as const;

  it('formats PACKAGE_V2 KG as packages, exact snapshot weight and price per kg', () => {
    expect(clientLineQuantity(packageKg)).toBe('2');
    expect(clientPackageWeight(packageKg)).toBe('1.5 kg');
    expect(clientTotalWeight(packageKg)).toBe('3 kg');
    expect(clientLinePrice(packageKg)).toBe('CHF 35.00/kg');
    expect(clientTotalWeight({ ...packageKg, quantity: '3.000', packageWeightKg: '0.750' })).toBe('2.25 kg');
  });

  it('keeps discrete PACKAGE_V2 and LEGACY lines semantically distinct', () => {
    const colis = { ...packageKg, productUnit: 'COLIS', packageWeightKg: null, unitPriceCents: '2500' } as const;
    const legacy = { ...packageKg, pricingModel: 'LEGACY', quantity: '1.500', packageWeightKg: null } as const;
    expect(clientLineQuantity(colis)).toBe('2');
    expect(clientLinePrice(colis)).toBe('CHF 25.00/colis');
    expect(clientPackageWeight(colis)).toBeNull();
    expect(clientLineQuantity(legacy)).toBe('1.5 kg');
    expect(clientLinePrice(legacy)).toBe('CHF 35.00');
    expect(clientTotalWeight(legacy)).toBeNull();
  });
});
