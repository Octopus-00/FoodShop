import { HttpErrorResponse } from '@angular/common/http';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminClaimDetailDto, AdminClaimDto, AdminClaimsPageDto } from './admin-claims-api.models';
import { AdminClaimsApiService } from './admin-claims-api.service';

// Captured HTTP requests protect the distinction between business order_number filters and internal identifiers, then flush mapped Claim DTOs locally.
describe('AdminClaimsApiService', () => {
  let service: AdminClaimsApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    service = TestBed.inject(AdminClaimsApiService);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  it('gets the list with exact optional filters and maps it', () => {
    service.list({ page: 2, limit: 40, status: 'OPEN', orderNumber: 'FS-20260911-ZSEIGQ' })
      .subscribe((value) => expect(value.items[0].claim.id).toBe(claim().id));
    const request = http.expectOne('/admin/claims?page=2&limit=40&status=OPEN&order_number=FS-20260911-ZSEIGQ');
    expect(request.request.method).toBe('GET');
    request.flush(page());
  });

  it('omits null filters', () => {
    service.list({ page: 1, limit: 40, status: null, orderNumber: null }).subscribe();
    const request = http.expectOne('/admin/claims?page=1&limit=40');
    expect(request.request.params.has('status')).toBeFalse();
    expect(request.request.params.has('order_number')).toBeFalse();
    request.flush({ ...page(), items: [] });
  });

  it('gets detail and posts the exact create body as JSON', () => {
    service.getClaim('9007199254740993').subscribe((value) => expect(value.events.length).toBe(1));
    http.expectOne('/admin/claims/9007199254740993').flush(detail());
    const body = { order_id: '9007199254740994', order_item_id: '9007199254740995', claimed_quantity: '1.250', reason: 'QUALITY_PROBLEM' as const, description: null };
    service.createClaim(body).subscribe((value) => expect(value.claimed_quantity).toBe('1.250'));
    const request = http.expectOne('/admin/claims');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(body);
    expect(request.request.headers.get('Content-Type')).toBe('application/json');
    request.flush(claim());
  });

  for (const type of ['CREDIT_NOTE', 'REPLACEMENT'] as const) {
    it(`posts the exact ${type} accept body and maps the terminal response`, () => {
      const body = { outcome: { type }, decision_comment: type === 'CREDIT_NOTE' ? null : '  accord  ' };
      service.acceptClaim('9007199254740993', body).subscribe((value) => {
        expect(value.claim.status).toBe('ACCEPTED');
        expect(value.outcome?.type).toBe(type);
      });
      const request = http.expectOne('/admin/claims/9007199254740993/accept');
      expect(request.request.method).toBe('POST');
      expect(request.request.body).toEqual(body);
      expect(request.request.headers.get('Content-Type')).toBe('application/json');
      request.flush(acceptedDetail(type));
    });
  }

  for (const comment of [null, '', '   ', 'Motif exact']) {
    it(`posts the exact refuse comment ${JSON.stringify(comment)}`, () => {
      const body = { decision_comment: comment };
      service.refuseClaim('90071992547409931234', body).subscribe((value) => {
        expect(value.claim.status).toBe('REFUSED');
        expect(value.claim.decision_comment).toBe(comment);
      });
      const request = http.expectOne('/admin/claims/90071992547409931234/refuse');
      expect(request.request.method).toBe('POST');
      expect(request.request.body).toEqual(body);
      request.flush(refusedDetail(comment));
    });
  }

  it('prepares and delivers a Replacement with exact POST URLs, empty bodies and mapped responses', () => {
    const pending = acceptedDetail('REPLACEMENT');
    service.prepareReplacement('90071992547409931235').subscribe((value) => {
      expect(value.replacement?.status).toBe('PREPARED');
      expect(value.replacement?.plannedDeliveryDate).toBe('2026-09-18');
    });
    const prepare = http.expectOne('/admin/replacements/90071992547409931235/prepare');
    expect(prepare.request.method).toBe('POST');
    expect(prepare.request.body).toEqual({});
    expect(prepare.request.headers.get('Content-Type')).toBe('application/json');
    prepare.flush({ ...pending, replacement: replacementDto('PREPARED') });

    service.deliverReplacement('90071992547409931235').subscribe((value) => {
      expect(value.replacement?.status).toBe('DELIVERED');
      expect(value.replacement?.events.map((event) => event.eventType)).toEqual(['CREATED', 'PREPARED', 'DELIVERED']);
    });
    const deliver = http.expectOne('/admin/replacements/90071992547409931235/deliver');
    expect(deliver.request.method).toBe('POST');
    expect(deliver.request.body).toEqual({});
    expect(deliver.request.headers.get('Content-Type')).toBe('application/json');
    deliver.flush({ ...pending, replacement: replacementDto('DELIVERED') });
  });

  it('preserves backend Replacement errors', () => {
    for (const [method, code] of [
      ['prepareReplacement', 'replacement_insufficient_stock'],
      ['deliverReplacement', 'invalid_replacement_transition'],
    ] as const) {
      let failure: unknown;
      service[method]('30').subscribe({ error: (error) => failure = error });
      http.expectOne(`/admin/replacements/30/${method === 'prepareReplacement' ? 'prepare' : 'deliver'}`)
        .flush({ error: { code } }, { status: 409, statusText: 'Conflict' });
      expect(failure instanceof HttpErrorResponse).toBeTrue();
      expect((failure as HttpErrorResponse).error.error.code).toBe(code);
    }
  });

  it('turns malformed responses into mapper errors and propagates HTTP errors', () => {
    let malformed: unknown;
    service.getClaim('1').subscribe({ error: (error) => malformed = error });
    http.expectOne('/admin/claims/1').flush({ ...detail(), events: null });
    expect((malformed as Error).message).toBe('Invalid admin claims response');

    let failure: unknown;
    service.acceptClaim('2', { outcome: { type: 'CREDIT_NOTE' }, decision_comment: null })
      .subscribe({ error: (error) => failure = error });
    http.expectOne('/admin/claims/2/accept').flush({ error: { code: 'internal_error' } }, { status: 500, statusText: 'Server Error' });
    expect(failure instanceof HttpErrorResponse).toBeTrue();
  });
});

function claim(): AdminClaimDto {
  return {
    id: '9007199254740993', order_id: '9007199254740994', order_item_id: '9007199254740995',
    reason: 'QUALITY_PROBLEM', description: null, status: 'OPEN', claimed_quantity: '1.250',
    created_by_admin_user_id: '9007199254740996', created_at: '2026-09-15T10:00:00Z',
    updated_at: '2026-09-15T10:00:00Z', resolved_at: null,
    resolved_by_admin_user_id: null, decision_comment: null,
  };
}
function summary() {
  return {
    claim: claim(),
    order: { number: 'FS-1', customer_user_id: '9007199254740997', company_id: null, created_by_user_id: '9007199254740997', customer_number: null, customer_name: 'Client Test', customer_email: 'client@example.test', customer_phone: null },
    item: { product_reference: 'REF-1', product_name: 'Pommes', product_unit: 'KG', ordered_quantity: '5.000' },
  };
}
function page(): AdminClaimsPageDto { return { items: [summary()], page: 1, limit: 40, total: '1' }; }
function detail(): AdminClaimDetailDto {
  return {
    claim: claim(), order: summary().order,
    item: { ...summary().item, product_detail: 'Détail historique', product_origin: 'CH', unit_price_cents: 250, vat_rate: '2.60', line_ht_exact_cents: '1250.000', line_total_cents: '1250' },
    events: [{ id: '1', claim_id: claim().id, event_type: 'CREATED', created_by_admin_user_id: '9', created_at: '2026-09-15T10:00:00Z' }],
    outcome: null, credit_note: null, replacement: null,
  };
}
function acceptedDetail(type: 'CREDIT_NOTE' | 'REPLACEMENT'): AdminClaimDetailDto {
  return {
    ...detail(),
    claim: { ...claim(), status: 'ACCEPTED', resolved_at: '2026-09-15T11:00:00Z', resolved_by_admin_user_id: '9' },
    outcome: { id: '20', claim_id: claim().id, type, created_by_admin_user_id: '9', created_at: '2026-09-15T11:00:00Z' },
    credit_note: type === 'CREDIT_NOTE' ? {
      id: '21', claim_outcome_id: '20', source_invoice_id: '22', owner_user_id: '23', owner_company_id: null,
      initial_amount_cents: '790', remaining_amount_cents: '790', created_by_admin_user_id: '9',
      created_at: '2026-09-15T11:00:00Z',
    } : null,
    replacement: type === 'REPLACEMENT' ? replacementDto('PENDING') : null,
    events: [...detail().events, { id: '2', claim_id: claim().id, event_type: 'ACCEPTED', created_by_admin_user_id: '9', created_at: '2026-09-15T11:00:00Z' }],
  };
}
function replacementDto(status: 'PENDING' | 'PREPARED' | 'DELIVERED'): AdminClaimDetailDto['replacement'] {
  const prepared = status !== 'PENDING';
  const delivered = status === 'DELIVERED';
  return {
    id: '30', claim_outcome_id: '20', product_id: '31', product_reference: 'REF-1', product_name: 'Pommes', product_unit: 'KG', quantity: '1.250',
    delivery_address: 'Rue 1', delivery_postal_code: '1000', delivery_locality: 'Lausanne', delivery_country: 'CH', status,
    planned_delivery_date: prepared ? '2026-09-18' : null, created_by_admin_user_id: '9', created_at: '2026-09-15T11:00:00Z',
    updated_at: delivered ? '2026-09-17T11:00:00Z' : prepared ? '2026-09-16T11:00:00Z' : '2026-09-15T11:00:00Z',
    prepared_by_admin_user_id: prepared ? '9' : null, prepared_at: prepared ? '2026-09-16T11:00:00Z' : null,
    delivered_by_admin_user_id: delivered ? '9' : null, delivered_at: delivered ? '2026-09-17T11:00:00Z' : null,
    events: [{ id: '31', replacement_id: '30', event_type: 'CREATED', admin_user_id: '9', created_at: '2026-09-15T11:00:00Z' },
      ...(prepared ? [{ id: '32', replacement_id: '30', event_type: 'PREPARED' as const, admin_user_id: '9', created_at: '2026-09-16T11:00:00Z' }] : []),
      ...(delivered ? [{ id: '33', replacement_id: '30', event_type: 'DELIVERED' as const, admin_user_id: '9', created_at: '2026-09-17T11:00:00Z' }] : [])],
  };
}
function refusedDetail(comment: string | null): AdminClaimDetailDto {
  return {
    ...detail(),
    claim: { ...claim(), status: 'REFUSED', resolved_at: '2026-09-15T11:00:00Z', resolved_by_admin_user_id: '9', decision_comment: comment },
    events: [...detail().events, { id: '2', claim_id: claim().id, event_type: 'REFUSED', created_by_admin_user_id: '9', created_at: '2026-09-15T11:00:00Z' }],
    outcome: null,
  };
}
