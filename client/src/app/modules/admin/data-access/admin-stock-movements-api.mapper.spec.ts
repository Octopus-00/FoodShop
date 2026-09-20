import {mapAdminStockMovementPage} from './admin-stock-movements-api.mapper';
import {AdminStockMovementPageDto} from './admin-stock-movements-api.models';

describe('mapAdminStockMovementPage', () => {
  const replacement = {
    id: '12265', product_id: '49411', product_reference: 'RIZ001',
    product_name: 'ALEVA PAPRIKA FORT 150G', movement_type: 'REPLACEMENT',
    quantity: '1.000', quantity_before: '990.000', quantity_after: '989.000',
    reason: 'Préparation remplacement', created_by: '4623',
    actor_name: 'Admin FoodShop Dev', actor_email: null,
    created_at: '2026-09-15T22:03:06.185917Z', order_item_id: null, order: null,
  } as const;

  it('maps a replacement while retaining historical values and no order link', () => {
    const page: AdminStockMovementPageDto = {items: [replacement], page: 1, limit: 40, total: '34'};
    const item = mapAdminStockMovementPage(page).items[0];
    expect(item.movementType).toBe('REPLACEMENT');
    expect(item.productReference).toBe('RIZ001');
    expect(item.productName).toBe('ALEVA PAPRIKA FORT 150G');
    expect([item.quantity, item.quantityBefore, item.quantityAfter]).toEqual(['1.000', '990.000', '989.000']);
    expect(item.reason).toBe('Préparation remplacement');
    expect(item.order).toBeNull();
  });

  it('still rejects unknown movement types', () => {
    const unknown = {...replacement, movement_type: 'UNKNOWN_TYPE'};
    expect(() => mapAdminStockMovementPage({items: [unknown], page: 1, limit: 40, total: '1'} as unknown as AdminStockMovementPageDto))
      .toThrowError('Invalid stock movement item');
  });
});
