import { mapCreatedPackagingMovement, mapPackagingBalance, mapPackagingMovements } from './admin-company-packaging-api.mapper';

describe('admin Company packaging mappers', () => {
  it('keeps BIGINT identifiers and signed ledger quantities exact', () => {
    const items = mapPackagingBalance({ items: [{ packaging_type_id: '9007199254740993', name: 'Palox', unit_value_cents: 8000, active: false, sort_order: 4, balance: '-9007199254740993' }] });
    expect(items[0].packagingTypeId).toBe('9007199254740993');
    expect(items[0].balance).toBe(-9007199254740993n);
  });

  it('accepts exactly the four persisted movement kinds and nullable links', () => {
    for (const movementType of ['DELIVERY', 'RETURN', 'ADJUSTMENT', 'OPENING_BALANCE']) {
      const items = mapPackagingMovements({ items: [movementDto(movementType)] });
      expect(items[0].movementType).toBe(movementType);
      expect(items[0].orderId).toBeNull();
    }
  });

  it('maps the authoritative creation response', () => {
    const created = mapCreatedPackagingMovement({ movement: movementDto('RETURN'), balance: '-5' });
    expect(created.movement.quantityDelta).toBe(-17n);
    expect(created.balance).toBe(-5n);
  });

  it('rejects number quantities, unknown movement kinds and extra fields', () => {
    expect(() => mapPackagingBalance({ items: [{ packaging_type_id: '1', name: 'G1', unit_value_cents: 1000, active: true, sort_order: 1, balance: 3 }] })).toThrow();
    expect(() => mapPackagingMovements({ items: [movementDto('DELIVERY', { movement_type: 'OTHER' })] })).toThrow();
    expect(() => mapPackagingMovements({ items: [movementDto('DELIVERY', { private_note: 'leak' })] })).toThrow();
  });
});

function movementDto(movementType: string, overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: '9223372036854775807', packaging_type_id: '9007199254740993', packaging_type_name: 'IFCO LL',
    movement_type: movementType, quantity_delta: '-17', occurred_at: '2026-09-10T08:00:00Z', order_id: null,
    reason: 'Retour', created_by_user_id: '7', created_at: '2026-09-10T08:00:01Z', ...overrides,
  };
}
