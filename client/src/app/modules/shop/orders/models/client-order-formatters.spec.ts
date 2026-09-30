import { clientCashRounding, clientCivilDate, clientLinePrice, clientLineQuantity, clientMoney, clientOrderStatusKey, clientPackageWeight, clientPaymentModeKey, clientPaymentStatusKey, clientQuantity, clientTotalWeight, clientTotalWeightValue, publicOrderEventKey } from './client-order-formatters';

describe('client order formatters', () => {
  it('formats exact cents without floating point', () => {
    expect([clientMoney('1'), clientMoney('450'), clientMoney('6551')]).toEqual(['CHF 0.01', 'CHF 4.50', 'CHF 65.51']);
  });
  it('formats exact quantities without parsing them as numbers', () => {
    expect(['2.000', '2.500', '0.125'].map(clientQuantity)).toEqual(['2', '2.5', '0.125']);
  });
  it('formats civil dates without timezone conversion', () => {
    expect(['2026-09-17', '2026-01-01', '2026-12-31'].map(clientCivilDate)).toEqual([
      '17.09.2026', '01.01.2026', '31.12.2026',
    ]);
    for (const invalid of ['2026-02-29', '2026-13-01', '2026-01-32', '17.09.2026']) {
      expect(() => clientCivilDate(invalid)).toThrowError(TypeError);
    }
  });
  it('formats signed cash rounding without floating point', () => {
    expect(['2', '-2', '0'].map(clientCashRounding)).toEqual(['+0.02 CHF', '-0.02 CHF', '0.00 CHF']);
  });
  it('maps business codes to semantic translation keys with safe fallbacks', () => {
    expect(['PENDING', 'VALIDATED', 'PREPARATION', 'DELIVERY', 'DELIVERED', 'CANCELLED'].map(clientOrderStatusKey)).toEqual([
      'shop.orders.status.pending', 'shop.orders.status.validated', 'shop.orders.status.preparation',
      'shop.orders.status.delivery', 'shop.orders.status.delivered', 'shop.orders.status.cancelled',
    ]);
    expect(clientOrderStatusKey('FUTURE')).toBe('shop.orders.status.unknown');
    expect(['INVOICE', 'DELIVERY'].map(clientPaymentModeKey)).toEqual([
      'shop.orders.payment.mode.invoice', 'shop.orders.payment.mode.delivery',
    ]);
    expect(clientPaymentModeKey('FUTURE')).toBe('shop.orders.payment.mode.unknown');
    expect(['PENDING', 'PAID', 'OVERDUE'].map(clientPaymentStatusKey)).toEqual([
      'shop.orders.payment.status.pending', 'shop.orders.payment.status.paid',
      'shop.orders.payment.status.overdue',
    ]);
    expect(clientPaymentStatusKey('FUTURE')).toBe('shop.orders.payment.status.unknown');
    expect(['CREATED', 'VALIDATED', 'PREPARATION_STARTED', 'DELIVERY_STARTED', 'DELIVERED', 'CANCELLED'].map(publicOrderEventKey)).toEqual([
      'shop.orders.event.created', 'shop.orders.event.validated', 'shop.orders.event.preparationStarted',
      'shop.orders.event.deliveryStarted', 'shop.orders.event.delivered', 'shop.orders.event.cancelled',
    ]);
    expect(publicOrderEventKey('FUTURE')).toBe('shop.orders.event.unknown');
  });
});

describe('client line snapshot formatters', () => {
  const packageKg = { pricingModel: 'PACKAGE_V2', productUnit: 'KG', quantity: '2.000', unitPriceCents: '3500', packageWeightKg: '1.500' } as const;

  it('formats PACKAGE_V2 KG as packages, exact snapshot weight and price per kg', () => {
    expect(clientLineQuantity(packageKg)).toBe('2');
    expect(clientPackageWeight(packageKg)).toBe('1.5 kg');
    expect(clientTotalWeight(packageKg)).toBe('3 kg');
    expect(clientTotalWeightValue(packageKg)).toBe('3');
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
