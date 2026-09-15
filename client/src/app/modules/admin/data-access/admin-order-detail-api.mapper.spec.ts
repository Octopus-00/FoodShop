import { mapAdminOrderDetail } from './admin-order-detail-api.mapper';
import { AdminOrderDetailDto } from './admin-order-detail-api.models';

describe('Admin Order Detail API mapper', () => {
  it('accepts every historical and item history event type', () => {
    const mapped = mapAdminOrderDetail(
      detailWithEvents([
        historicalEvent('1', 'CREATED'),
        historicalEvent('2', 'VALIDATED'),
        historicalEvent('3', 'PREPARATION_STARTED'),
        historicalEvent('4', 'DELIVERY_STARTED'),
        historicalEvent('5', 'DELIVERED'),
        historicalEvent('6', 'CANCELLED'),
        historicalEvent('10', 'PAYMENT_RECEIVED'),
        historicalEvent('11', 'PAYMENT_SETTLED_BY_CREDIT'),
        itemEvent('7', 'ITEM_ADDED', null, '2.000'),
        itemEvent('8', 'ITEM_UPDATED', '2.000', '2.500'),
        itemEvent('9', 'ITEM_REMOVED', '2.500', null),
      ]),
    );
    expect(mapped.events.map((event) => event.event_type)).toEqual([
      'CREATED',
      'VALIDATED',
      'PREPARATION_STARTED',
      'DELIVERY_STARTED',
      'DELIVERED',
      'CANCELLED',
      'PAYMENT_RECEIVED',
      'PAYMENT_SETTLED_BY_CREDIT',
      'ITEM_ADDED',
      'ITEM_UPDATED',
      'ITEM_REMOVED',
    ]);
  });

  it('rejects an unknown event type received from the wire', () => {
    expect(() => mapAdminOrderDetail(detailWithEvents([historicalEvent('1', 'UNKNOWN')]))).toThrowError(
      'Invalid admin order event response',
    );
  });

  it('rejects malformed item payloads and item data on historical events', () => {
    const invalid = [
      itemEvent('1', 'ITEM_ADDED', '1.000', '2.000'),
      itemEvent('2', 'ITEM_UPDATED', null, '2.000'),
      itemEvent('3', 'ITEM_UPDATED', '2.000', '2.000'),
      itemEvent('4', 'ITEM_REMOVED', '2.000', '3.000'),
      { ...historicalEvent('5', 'CREATED'), item: itemPayload(null, '1.000') },
      { ...historicalEvent('8', 'PAYMENT_RECEIVED'), item: itemPayload(null, '1.000') },
      { ...historicalEvent('9', 'PAYMENT_SETTLED_BY_CREDIT'), item: itemPayload(null, '1.000') },
      { ...itemEvent('6', 'ITEM_ADDED', null, '1.000'), item: null },
      { ...itemEvent('7', 'ITEM_ADDED', null, '0.000') },
    ];
    invalid.forEach((event) => {
      expect(() => mapAdminOrderDetail(detailWithEvents([event]))).toThrowError(
        'Invalid admin order event response',
      );
    });
  });

  it('enforces the persisted TTC rounding contract', () => {
    const valid = detailWithEvents([]);
    expect(mapAdminOrderDetail({
      ...valid,
      totals: { ...valid.totals, cash_rounding_cents: '-2', total_ttc_rounding_policy: 'CASH_0_05' },
    }).totals.cash_rounding_cents).toBe('-2');
    expect(() => mapAdminOrderDetail({
      ...valid,
      totals: { ...valid.totals, cash_rounding_cents: '2', total_ttc_rounding_policy: 'CENT' },
    })).toThrowError('Invalid admin order detail response');
  });
});

function historicalEvent(id: string, eventType: string): AdminOrderDetailDto['events'][number] {
  return { id, event_type: eventType, created_by_user_id: '2', created_at: '2026-09-07T10:00:00Z', item: null };
}

function itemPayload(quantityBefore: string | null, quantityAfter: string | null) {
  return {
    order_item_id: '9007199254740993',
    product_id: '9007199254740994',
    reference: 'REF-SNAPSHOT',
    name: 'Produit snapshot',
    quantity_before: quantityBefore,
    quantity_after: quantityAfter,
  };
}

function itemEvent(id: string, eventType: string, quantityBefore: string | null, quantityAfter: string | null): AdminOrderDetailDto['events'][number] {
  return { ...historicalEvent(id, eventType), item: itemPayload(quantityBefore, quantityAfter) };
}

function detailWithEvents(events: AdminOrderDetailDto['events']): AdminOrderDetailDto {
  return {
    id: '1',
    order_number: 'FS-20260907-ABC123',
    customer_user_id: '2',
    company_id: null,
    created_by_user_id: '2',
    customer_type: 'INDIVIDUAL',
    status: 'PENDING',
    payment_mode: 'DELIVERY',
    payment_status: 'PENDING',
    planned_delivery_date: '2026-09-08',
    customer: { number: null, name: 'Client test', email: null, phone: null },
    delivery_address: {
      address: 'Rue Test 1',
      postal_code: '1000',
      locality: 'Lausanne',
      country: 'CH',
    },
    totals: {
      total_ht_exact_cents: '1000.000',
      total_ht_cents: '1000',
      total_vat_cents: '81',
      cash_rounding_cents: '0',
      total_ttc_cents: '1081',
      total_ttc_rounding_policy: 'CENT',
    },
    created_at: '2026-09-07T10:00:00Z',
    updated_at: '2026-09-07T10:00:00Z',
    items: [],
    events,
  };
}
