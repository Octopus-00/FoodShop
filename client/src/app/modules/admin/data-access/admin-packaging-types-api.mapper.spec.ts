import { mapAdminPackagingTypes } from './admin-packaging-types-api.mapper';

describe('mapAdminPackagingTypes', () => {
  it('preserves exact BIGINT strings and maps ordered active types', () => {
    const items = mapAdminPackagingTypes({ items: [{ id: '9223372036854775807', name: 'Palox', unit_value_cents: 8000, active: true, sort_order: 4 }] });
    expect(items[0]).toEqual({ id: '9223372036854775807', name: 'Palox', unitValueCents: 8000, sortOrder: 4 });
  });

  it('rejects malformed, inactive, non canonical and unordered responses', () => {
    for (const value of [
      null,
      { items: [{ id: '01', name: 'IFCO', unit_value_cents: 320, active: true, sort_order: 1 }] },
      { items: [{ id: '1', name: 'IFCO', unit_value_cents: 320, active: false, sort_order: 1 }] },
      { items: [{ id: '2', name: 'G1', unit_value_cents: 1000, active: true, sort_order: 2 }, { id: '1', name: 'IFCO', unit_value_cents: 320, active: true, sort_order: 1 }] },
    ]) {
      expect(() => mapAdminPackagingTypes(value)).toThrow();
    }
  });
});
