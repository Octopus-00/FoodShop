import { mapClientOrderDetail, mapClientOrderPage } from './client-orders-api.mapper';

// Fixtures intentionally mix LEGACY and PACKAGE_V2 snapshots so runtime mapping preserves the pricing semantics stored with each historical order.
describe('client orders mapper', () => {
  for (const total of ['0', '357', '9007199254740993', '9223372036854775807']) {
    it(`preserves total ${total} as an exact string`, () => {
      expect(mapClientOrderPage({ items: [], page: 1, limit: 40, total }).total).toBe(total);
    });
  }

  it('preserves BIGINT, money, quantity and timestamps exactly without requiring a planned delivery date', () => {
    const page = mapClientOrderPage({ items: [summary()], page: 1, limit: 40, total: '9007199254740993' });
    expect(page.total).toBe('9007199254740993');
    expect(page.items[0].id).toBe('9223372036854775807');
    expect(page.items[0].totalTtcCents).toBe('6551');

    const detail = mapClientOrderDetail(detailDto());
    expect(detail.items.map((item) => item.quantity)).toEqual(['2.000', '2.500', '0.125']);
    expect(detail.items[0].lineTotalCents).toBe('1');
    expect(detail.timeline.map((event) => event.eventType)).toEqual(['CREATED', 'DELIVERED']);
    expect(detail.items[0]).toEqual(jasmine.objectContaining({ pricingModel: 'LEGACY', packageWeightKg: null }));
  });

  it('maps strict PACKAGE_V2 snapshots while preserving all historical units for LEGACY', () => {
    const value = detailDto();
    const base = value.items[0];
    const mapped = mapClientOrderDetail({
      ...value,
      items: [
        { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'KG', quantity: '2.000', package_weight_kg: '1.500' },
        { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'PIECE', quantity: '2.000', package_weight_kg: null },
        ...['G', 'L', 'ML'].map((product_unit) => ({ ...base, pricing_model: 'LEGACY', product_unit })),
      ],
    });
    expect(mapped.items[0]).toEqual(jasmine.objectContaining({ pricingModel: 'PACKAGE_V2', productUnit: 'KG', quantity: '2.000', packageWeightKg: '1.500' }));
    expect(mapped.items.slice(2).map((item) => item.productUnit)).toEqual(['G', 'L', 'ML']);
  });

  it('rejects unknown or incoherent pricing snapshots', () => {
    const value = detailDto();
    const base = value.items[0];
    for (const item of [
      { ...base, pricing_model: 'FUTURE' },
      { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'KG', quantity: '2.000', package_weight_kg: null },
      { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'KG', quantity: '1.500', package_weight_kg: '1.500' },
      { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'G', quantity: '2.000', package_weight_kg: null },
    ]) expect(() => mapClientOrderDetail({ ...value, items: [item] })).toThrowError(TypeError);
  });

  for (const status of ['PENDING', 'VALIDATED', 'PREPARATION', 'DELIVERY', 'DELIVERED', 'CANCELLED']) {
    it(`accepts status ${status}`, () => expect(mapClientOrderPage({ items: [{ ...summary(), status }], page: 1, limit: 40, total: '1' }).items[0].status).toBe(status));
  }

  for (const paymentMode of ['INVOICE', 'DELIVERY']) {
    for (const paymentStatus of ['PENDING', 'PAID', 'OVERDUE']) {
      it(`accepts payment ${paymentMode}/${paymentStatus}`, () => {
        const result = mapClientOrderPage({
          items: [{ ...summary(), payment_mode: paymentMode, payment_status: paymentStatus }],
          page: 1,
          limit: 40,
          total: '1',
        });
        expect(result.items[0].paymentMode).toBe(paymentMode);
        expect(result.items[0].paymentStatus).toBe(paymentStatus);
      });
    }
  }

  it('accepts every public timeline event', () => {
    const events = ['CREATED', 'VALIDATED', 'PREPARATION_STARTED', 'DELIVERY_STARTED', 'DELIVERED', 'CANCELLED'];
    const value = detailDto();
    const result = mapClientOrderDetail({
      ...value,
      timeline: events.map((event_type) => ({ event_type, created_at: '2026-09-08T10:00:00Z' })),
    });
    expect(result.timeline.map((event) => event.eventType)).toEqual([
      'CREATED', 'VALIDATED', 'PREPARATION_STARTED', 'DELIVERY_STARTED', 'DELIVERED', 'CANCELLED',
    ]);
  });

  it('rejects unknown status, payment and internal timeline events', () => {
    expect(() => mapClientOrderPage({ items: [{ ...summary(), status: 'UNKNOWN' }], page: 1, limit: 40, total: '1' })).toThrowError(TypeError);
    expect(() => mapClientOrderPage({ items: [{ ...summary(), payment_mode: 'CARD' }], page: 1, limit: 40, total: '1' })).toThrowError(TypeError);
    const value = detailDto();
    expect(() => mapClientOrderDetail({ ...value, timeline: [{ event_type: 'ITEM_ADDED', created_at: '2026-09-08T10:00:00Z' }] })).toThrowError(TypeError);
  });

  it('enforces the persisted TTC rounding contract', () => {
    const value = detailDto();
    expect(mapClientOrderDetail({
      ...value,
      totals: { ...value.totals, cash_rounding_cents: '2', total_ttc_rounding_policy: 'CASH_0_05' },
    }).totals.cashRoundingCents).toBe('2');
    expect(() => mapClientOrderDetail({
      ...value,
      totals: { ...value.totals, cash_rounding_cents: '2', total_ttc_rounding_policy: 'CENT' },
    })).toThrowError(TypeError);
  });
});

function summary() {
  return { id: '9223372036854775807', order_number: 'FS-20260908-ABC123', created_at: '2026-09-08T10:00:00Z', status: 'DELIVERED', payment_mode: 'DELIVERY', payment_status: 'PAID', total_ttc_cents: '6551' };
}

function detailDto() {
  const base = summary();
  const item = (quantity: string, total: string) => ({ product_reference: 'REF', product_name: 'Produit snapshot', product_detail: null, product_origin: null, product_unit: 'KG', quantity, unit_price_cents: 1, vat_rate: '8.10', line_ht_exact_cents: '1.000', line_total_cents: total, pricing_model: 'LEGACY', package_weight_kg: null });
  return { id: base.id, order_number: base.order_number, created_at: base.created_at, status: base.status, payment_mode: base.payment_mode, payment_status: base.payment_status, customer: { number: null, name: 'Client', email: null, phone: null }, delivery_address: { address: 'Rue 1', postal_code: '1000', locality: 'Lausanne', country: 'CH' }, items: [item('2.000', '1'), item('2.500', '450'), item('0.125', '6551')], totals: { total_ht_exact_cents: '6060.000', total_ht_cents: '6060', total_vat_cents: '491', cash_rounding_cents: '0', total_ttc_cents: '6551', total_ttc_rounding_policy: 'CENT' }, timeline: [{ event_type: 'CREATED', created_at: '2026-09-08T10:00:00Z' }, { event_type: 'DELIVERED', created_at: '2026-09-09T10:00:00Z' }] };
}
