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
    expect(open.creditNote).toBeNull();
    expect(open.item.productDetail).toBe('Détail historique');
    expect(open.events[0].eventType).toBe('CREATED');

    const refused = mapAdminClaimDetail(terminalDetail('REFUSED', null));
    expect(refused.claim.status).toBe('REFUSED');
    expect(refused.outcome).toBeNull();
    expect(refused.creditNote).toBeNull();
    expect(refused.claim.resolvedAt).toEqual(new Date('2026-09-15T11:00:00Z'));
  });

  for (const type of ['CREDIT_NOTE', 'REPLACEMENT'] as const) {
    it(`maps an ACCEPTED detail with ${type}`, () => {
      const mapped = mapAdminClaimDetail(terminalDetail('ACCEPTED', type));
      expect(mapped.outcome?.type).toBe(type);
      expect(mapped.outcome?.claimId).toBe(mapped.claim.id);
      expect(mapped.outcome?.createdAt).toEqual(new Date('2026-09-15T11:00:00Z'));
      expect(mapped.creditNote?.claimOutcomeId ?? null).toBe(type === 'CREDIT_NOTE' ? mapped.outcome!.id : null);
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

  it('maps exact CREDIT_NOTE values for Individual and Company ownership', () => {
    const individual = mapAdminClaimDetail(terminalDetail('ACCEPTED', 'CREDIT_NOTE'));
    expect(individual.creditNote).toEqual(jasmine.objectContaining({
      id: '90071992547409931231', claimOutcomeId: '9007199254740998',
      sourceInvoiceId: '90071992547409931232', ownerUserId: '90071992547409931233',
      ownerCompanyId: null, initialAmountCents: '123456789012345678901',
      remainingAmountCents: '123456789012345678901', createdByAdminUserId: '9007199254740999',
    }));
    expect(individual.creditNote?.createdAt).toEqual(new Date('2026-09-15T11:00:00.000000123Z'));

    for (const name of ['Company principal', 'Employee-created Company']) {
      const dto = { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'),
        credit_note: { ...creditNote(), owner_user_id: null, owner_company_id: '90071992547409931234', remaining_amount_cents: '0' } };
      const company = mapAdminClaimDetail(dto);
      expect(company.creditNote?.ownerUserId).toBeNull();
      expect(company.creditNote?.ownerCompanyId).toBe('90071992547409931234', name);
      expect(company.creditNote?.remainingAmountCents).toBe('0');
    }
  });

  it('accepts a Credit Note remaining amount below its initial amount', () => {
    const dto = { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'),
      credit_note: { ...creditNote(), remaining_amount_cents: '790' } };
    expect(mapAdminClaimDetail(dto).creditNote?.remainingAmountCents).toBe('790');
  });

  it('rejects invalid Credit Note money, IDs, ownership, timestamps and linkage', () => {
    const invalidCreditNotes = [
      { ...creditNote(), initial_amount_cents: '0' },
      { ...creditNote(), initial_amount_cents: '-1' },
      { ...creditNote(), remaining_amount_cents: '-1' },
      { ...creditNote(), remaining_amount_cents: '123456789012345678902' },
      { ...creditNote(), initial_amount_cents: '1.00' },
      { ...creditNote(), initial_amount_cents: '1e2' },
      { ...creditNote(), initial_amount_cents: ' 1' },
      { ...creditNote(), initial_amount_cents: '01' },
      { ...creditNote(), owner_user_id: null, owner_company_id: null },
      { ...creditNote(), owner_company_id: '8' },
      { ...creditNote(), claim_outcome_id: '2' },
      { ...creditNote(), created_at: 'not-a-date' },
      { ...creditNote(), id: '01' },
      { ...creditNote(), source_invoice_id: '0' },
      { ...creditNote(), owner_user_id: '+1' },
      { ...creditNote(), created_by_admin_user_id: '1.0' },
    ];
    for (const candidate of invalidCreditNotes) {
      const invalid = { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'), credit_note: candidate };
      expect(() => mapAdminClaimDetail(invalid)).toThrowError('Invalid admin claims response');
    }
  });

  it('rejects Credit Notes inconsistent with the Claim status or Outcome type', () => {
    const credit = creditNote();
    for (const invalid of [
      { ...detail(), credit_note: credit },
      { ...terminalDetail('REFUSED', null), credit_note: credit },
      { ...terminalDetail('ACCEPTED', 'REPLACEMENT'), credit_note: credit },
      { ...terminalDetail('ACCEPTED', 'CREDIT_NOTE'), credit_note: null },
    ]) expect(() => mapAdminClaimDetail(invalid)).toThrowError('Invalid admin claims response');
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
    outcome: null, credit_note: null,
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
    credit_note: type === 'CREDIT_NOTE' ? creditNote() : null,
  };
}

function creditNote() {
  return {
    id: '90071992547409931231', claim_outcome_id: outcome('CREDIT_NOTE').id,
    source_invoice_id: '90071992547409931232', owner_user_id: '90071992547409931233', owner_company_id: null,
    initial_amount_cents: '123456789012345678901', remaining_amount_cents: '123456789012345678901',
    created_by_admin_user_id: '9007199254740999', created_at: '2026-09-15T11:00:00.000000123Z',
  };
}

function outcome(type: AdminClaimOutcomeType) {
  return {
    id: '9007199254740998', claim_id: claim().id, type,
    created_by_admin_user_id: '9007199254740999', created_at: '2026-09-15T11:00:00Z',
  };
}
