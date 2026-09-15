import { mapAdminClaim, mapAdminClaimDetail, mapAdminClaimsPage } from './admin-claims-api.mapper';
import {
  AdminClaimDetailDto,
  AdminClaimDto,
  AdminClaimOutcomeType,
  AdminClaimsPageDto,
} from './admin-claims-api.models';

describe('admin claims mapper', () => {
  it('maps a Claim while preserving large IDs, exact quantity, dates and nullables', () => {
    const mapped = mapAdminClaim(claim());
    expect(mapped.id).toBe('9007199254740993');
    expect(mapped.claimed_quantity).toBe('1.250');
    expect(mapped.createdAt).toEqual(new Date('2026-09-15T10:00:00Z'));
    expect(mapped.resolvedAt).toBeNull();
    expect(Object.isFrozen(mapped)).toBeTrue();
  });

  it('maps list snapshots for Individual and Company and preserves total', () => {
    const dto: AdminClaimsPageDto = {
      items: [summary(), { ...summary(), order: { ...summary().order, company_id: '9007199254740998', created_by_user_id: '9007199254740999' } }],
      page: 1,
      limit: 40,
      total: '90071992547409931234',
    };
    const mapped = mapAdminClaimsPage(dto);
    expect(mapped.total).toBe(dto.total);
    expect(mapped.items[0].order.companyId).toBeNull();
    expect(mapped.items[1].order.companyId).toBe('9007199254740998');
    expect(mapped.items[1].order.createdByUserId).toBe('9007199254740999');
    expect(Object.isFrozen(mapped.items)).toBeTrue();
  });

  it('maps OPEN and REFUSED details without an outcome', () => {
    const open = mapAdminClaimDetail(detail());
    expect(open.outcome).toBeNull();
    expect(open.item.productDetail).toBe('Détail historique');
    expect(open.events[0].eventType).toBe('CREATED');

    const refused = mapAdminClaimDetail(terminalDetail('REFUSED', null));
    expect(refused.claim.status).toBe('REFUSED');
    expect(refused.outcome).toBeNull();
    expect(refused.claim.resolvedAt).toEqual(new Date('2026-09-15T11:00:00Z'));
  });

  for (const type of ['CREDIT_NOTE', 'REPLACEMENT'] as const) {
    it(`maps an ACCEPTED detail with ${type}`, () => {
      const mapped = mapAdminClaimDetail(terminalDetail('ACCEPTED', type));
      expect(mapped.outcome?.type).toBe(type);
      expect(mapped.outcome?.claimId).toBe(mapped.claim.id);
      expect(mapped.outcome?.createdAt).toEqual(new Date('2026-09-15T11:00:00Z'));
    });
  }

  it('rejects invalid enum, ID, quantity, timestamp, structure and arrays', () => {
    for (const invalid of [
      { ...claim(), status: 'BROKEN' },
      { ...claim(), id: '01' },
      { ...claim(), claimed_quantity: '1.25' },
      { ...claim(), created_at: 'bad' },
    ]) expect(() => mapAdminClaim(invalid as AdminClaimDto)).toThrowError('Invalid admin claims response');
    expect(() => mapAdminClaimsPage({ ...page(), items: null as never })).toThrowError('Invalid admin claims response');
    expect(() => mapAdminClaimDetail({ ...detail(), events: {} as never })).toThrowError('Invalid admin claims response');
  });

  it('rejects every partial or inconsistent resolution state', () => {
    const openWithOutcome = { ...detail(), outcome: outcome('CREDIT_NOTE') };
    const refusedWithOutcome = { ...terminalDetail('REFUSED', null), outcome: outcome('REPLACEMENT') };
    const acceptedWithoutOutcome = { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'), outcome: null };
    const wrongClaim = { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'), outcome: { ...outcome('CREDIT_NOTE'), claim_id: '2' } };
    const openResolved = { ...detail(), claim: { ...claim(), resolved_at: '2026-09-15T11:00:00Z', resolved_by_admin_user_id: '9' } };
    const refusedUnresolved = { ...detail(), claim: { ...claim(), status: 'REFUSED' as const } };
    for (const invalid of [openWithOutcome, refusedWithOutcome, acceptedWithoutOutcome, wrongClaim, openResolved, refusedUnresolved]) {
      expect(() => mapAdminClaimDetail(invalid)).toThrowError('Invalid admin claims response');
    }
  });

  it('rejects invalid outcome types, IDs and timestamps', () => {
    for (const invalidOutcome of [
      { ...outcome('CREDIT_NOTE'), type: 'REFUND' },
      { ...outcome('CREDIT_NOTE'), type: 'DISCOUNT' },
      { ...outcome('CREDIT_NOTE'), type: 'UNKNOWN' },
      { ...outcome('CREDIT_NOTE'), id: '01' },
      { ...outcome('CREDIT_NOTE'), created_by_admin_user_id: '0' },
      { ...outcome('CREDIT_NOTE'), created_at: 'not-a-date' },
    ]) {
      const invalid = { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'), outcome: invalidOutcome };
      expect(() => mapAdminClaimDetail(invalid as AdminClaimDetailDto)).toThrowError('Invalid admin claims response');
    }
  });
});

export function claim(): AdminClaimDto {
  return {
    id: '9007199254740993', order_id: '9007199254740994', order_item_id: '9007199254740995',
    reason: 'QUALITY_PROBLEM', description: null, status: 'OPEN', claimed_quantity: '1.250',
    created_by_admin_user_id: '9007199254740996', created_at: '2026-09-15T10:00:00Z',
    updated_at: '2026-09-15T10:00:00Z', resolved_at: null,
    resolved_by_admin_user_id: null, decision_comment: null,
  };
}

export function summary() {
  return {
    claim: claim(),
    order: {
      number: 'FS-1', customer_user_id: '9007199254740997', company_id: null,
      created_by_user_id: '9007199254740997', customer_number: null,
      customer_name: 'Client Test', customer_email: 'client@example.test', customer_phone: null,
    },
    item: { product_reference: 'REF-1', product_name: 'Pommes', product_unit: 'KG', ordered_quantity: '5.000' },
  };
}

export function page(): AdminClaimsPageDto {
  return { items: [summary()], page: 1, limit: 40, total: '1' };
}

export function detail(): AdminClaimDetailDto {
  return {
    claim: claim(), order: summary().order,
    item: { ...summary().item, product_detail: 'Détail historique', product_origin: 'CH', unit_price_cents: 250, vat_rate: '2.60', line_ht_exact_cents: '1250.000', line_total_cents: '1250' },
    events: [{ id: '1', claim_id: claim().id, event_type: 'CREATED', created_by_admin_user_id: '9', created_at: '2026-09-15T10:00:00Z' }],
    outcome: null,
  };
}

function terminalDetail(status: 'ACCEPTED' | 'REFUSED', type: AdminClaimOutcomeType | null): AdminClaimDetailDto {
  return {
    ...detail(),
    claim: {
      ...claim(), status, updated_at: '2026-09-15T11:00:00Z', resolved_at: '2026-09-15T11:00:00Z',
      resolved_by_admin_user_id: '9', decision_comment: '',
    },
    events: [...detail().events, { id: '2', claim_id: claim().id, event_type: status, created_by_admin_user_id: '9', created_at: '2026-09-15T11:00:00Z' }],
    outcome: type === null ? null : outcome(type),
  };
}

function outcome(type: AdminClaimOutcomeType) {
  return {
    id: '9007199254740998', claim_id: claim().id, type,
    created_by_admin_user_id: '9007199254740999', created_at: '2026-09-15T11:00:00Z',
  };
}
