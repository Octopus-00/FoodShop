import { mapClientInvoice } from './client-invoices-api.mapper';

// Historical invoice fixtures keep exact string amounts and line snapshots so mapping cannot silently recompute current catalogue values.
describe('client invoice mapper', () => {
  it('preserves BIGINT, money, quantity and VAT decimals as exact strings', () => {
    const invoice = mapClientInvoice(fixture());
    expect(invoice.id).toBe('9223372036854775807');
    expect(invoice.items[0].id).toBe('9007199254740993');
    expect(invoice.items.map((item) => item.quantity)).toEqual(['2.000', '2.500', '0.125']);
    expect(invoice.items.map((item) => item.unitPriceCents)).toEqual(['1', '450', '6551']);
    expect(invoice.vatSummaries[0].taxableBaseExactCents).toBe('7002.125');
    expect(invoice.totals.totalTtcCents).toBe('7570');
    expect(invoice.totals.creditAppliedCents).toBe('103');
    expect(invoice.totals.amountDueCents).toBe('7467');
    expect(invoice.issuedAt.toISOString()).toBe('2026-09-08T10:00:00.000Z');
    expect(invoice.items[0]).toEqual(jasmine.objectContaining({ pricingModel: 'LEGACY', packageWeightKg: null }));
  });

  it('maps strict PACKAGE_V2 snapshots while preserving historical G, L and ML lines', () => {
    const value = fixture();
    const base = value.items[0];
    const invoice = mapClientInvoice({
      ...value,
      items: [
        { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'KG', quantity: '2.000', package_weight_kg: '1.500' },
        { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'PIECE', quantity: '2.000', package_weight_kg: null },
        ...['G', 'L', 'ML'].map((product_unit) => ({ ...base, pricing_model: 'LEGACY', product_unit })),
      ],
    });
    expect(invoice.items[0]).toEqual(jasmine.objectContaining({ pricingModel: 'PACKAGE_V2', packageWeightKg: '1.500' }));
    expect(invoice.items.slice(2).map((item) => item.productUnit)).toEqual(['G', 'L', 'ML']);
  });

  it('rejects unknown or incoherent pricing snapshots', () => {
    const value = fixture();
    const base = value.items[0];
    for (const item of [
      { ...base, pricing_model: 'FUTURE' },
      { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'KG', package_weight_kg: null },
      { ...base, pricing_model: 'PACKAGE_V2', product_unit: 'KG', quantity: '1.500', package_weight_kg: '1.500' },
      { ...base, pricing_model: 'LEGACY', package_weight_kg: '1.500' },
    ]) expect(() => mapClientInvoice({ ...value, items: [item] })).toThrowError(TypeError);
  });

  it('accepts only the real payment enums and nullable snapshots', () => {
    for (const paymentMode of ['INVOICE', 'DELIVERY']) {
      for (const paymentStatus of ['PENDING', 'PAID', 'OVERDUE']) {
        const invoice = mapClientInvoice({ ...fixture(), payment_mode: paymentMode, payment_status: paymentStatus });
        expect(invoice.paymentMode).toBe(paymentMode);
        expect(invoice.paymentStatus).toBe(paymentStatus);
      }
    }
    const invoice = mapClientInvoice(fixture());
    expect(invoice.customer.email).toBeNull();
    expect(invoice.items[0].productId).toBeNull();
  });

  it('rejects unsafe identifiers, numbers, enums, dates and booleans', () => {
    expect(() => mapClientInvoice({ ...fixture(), id: 9007199254740993 })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), id: '01' })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), payment_mode: 'CARD' })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), payment_status: 'REFUNDED' })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), invoice_date: '08.09.2026' })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), invoice_date: '2026-02-29' })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), has_pdf: 'true' })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), totals: { total_ht_cents: 7002, total_vat_cents: '568', cash_rounding_cents: '0', total_ttc_cents: '7570', credit_applied_cents: '103', amount_due_cents: '7467', total_ttc_rounding_policy: 'CENT' } })).toThrowError(TypeError);
    expect(() => mapClientInvoice({ ...fixture(), totals: { ...fixture().totals, cash_rounding_cents: '2', total_ttc_rounding_policy: 'CENT' } })).toThrowError(TypeError);
  });

  it('maps zero, partial, full and NUMERIC(21,0) settlements exactly', () => {
    for (const [total, credit, due] of [
      ['1000', '0', '1000'],
      ['1000', '103', '897'],
      ['1000', '1000', '0'],
      ['999999999999999999999', '1', '999999999999999999998'],
    ]) {
      const mapped = mapClientInvoice({
        ...fixture(),
        totals: { ...fixture().totals, total_ttc_cents: total, credit_applied_cents: credit, amount_due_cents: due },
      });
      expect(mapped.totals).toEqual(jasmine.objectContaining({
        totalTtcCents: total,
        creditAppliedCents: credit,
        amountDueCents: due,
      }));
    }
  });

  it('rejects malformed or inconsistent settlement totals', () => {
    for (const [credit, due] of [
      ['-1', '1001'],
      ['1.0', '999'],
      ['1e2', '900'],
      [' 1', '999'],
      ['103', '898'],
    ]) {
      expect(() => mapClientInvoice({
        ...fixture(),
        totals: { ...fixture().totals, total_ttc_cents: '1000', credit_applied_cents: credit, amount_due_cents: due },
      })).toThrowError(TypeError);
    }
  });
});

export function fixture() {
  const item = (id: string, quantity: string, price: string, total: string) => ({
    id, product_id: null, product_reference: 'REF', product_name: 'Snapshot', product_detail: null,
    product_origin: null, product_unit: 'KG', quantity, unit_price_cents: price, vat_rate: '8.10',
    line_ht_exact_cents: `${total}.000`, total_ht_cents: total, total_vat_cents: '1', total_ttc_cents: `${BigInt(total) + 1n}`,
    pricing_model: 'LEGACY', package_weight_kg: null,
  });
  return {
    id: '9223372036854775807', invoice_number: 'INV-20260908-A1B2C3', invoice_date: '2026-09-08',
    issued_at: '2026-09-08T10:00:00Z', order_number: 'FS-48C',
    seller: { legal_name: 'FoodShop', address: 'Rue 1', postal_code: '1000', locality: 'Lausanne', country: 'CH', uid: null, vat_number: null, email: 'seller@example.invalid', phone: '+41000', has_logo: true },
    customer: { number: null, name: 'Client snapshot', email: null, phone: null },
    billing_address: { address: 'Rue 2', postal_code: '2000', locality: 'Neuchâtel', country: 'CH' },
    payment_mode: 'INVOICE', payment_status: 'PENDING',
    items: [item('9007199254740993', '2.000', '1', '1'), item('9007199254740994', '2.500', '450', '450'), item('9007199254740995', '0.125', '6551', '6551')],
    vat_summaries: [{ vat_rate: '8.10', taxable_base_exact_cents: '7002.125', taxable_base_cents: '7002', vat_amount_cents: '568' }],
    totals: { total_ht_cents: '7002', total_vat_cents: '568', cash_rounding_cents: '0', total_ttc_cents: '7570', credit_applied_cents: '103', amount_due_cents: '7467', total_ttc_rounding_policy: 'CENT' }, has_pdf: true,
  };
}
