import { HttpErrorResponse } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminClaimsApiService } from '../../data-access/admin-claims-api.service';
import { AdminClaimDetail, AdminClaimOutcomeType } from '../../data-access/admin-claims-api.models';
import { AdminClaimDetailPage } from './admin-claim-detail';

// The fixture combines historical OrderItem snapshots, outcomes and replacement actions so terminal Claim workflows are verified from the persisted record.
describe('AdminClaimDetailPage', () => {
  let api: jasmine.SpyObj<AdminClaimsApiService>;

  async function configure(id = '10'): Promise<void> {
    api = jasmine.createSpyObj('AdminClaimsApiService', ['getClaim', 'acceptClaim', 'refuseClaim', 'prepareReplacement', 'deliverReplacement']);
    await TestBed.configureTestingModule({
      imports: [AdminClaimDetailPage],
      providers: [
        provideRouter([]),
        { provide: AdminClaimsApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { snapshot: { paramMap: { get: () => id } } } },
      ],
    }).compileComponents();
  }

  afterEach(() => TestBed.resetTestingModule());

  it('shows loading then OPEN actions with no selected outcome', async () => {
    await configure();
    const pending = new Subject<AdminClaimDetail>();
    api.getClaim.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement');
    pending.next(detail());
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent;
    expect(text).toContain('Société Test');
    expect(text).toContain('Auteur Employee');
    expect(text).toContain('Détail historique');
    expect(text).toContain('Réclamation créée');
    expect(button(fixture, 'Accepter').disabled).toBeTrue();
    expect(button(fixture, 'Refuser').disabled).toBeFalse();
    expect(fixture.componentInstance.decisionForm.controls.outcome.value).toBeNull();
    expect(text).not.toContain('Décision accordée');
    expect(fixture.nativeElement.querySelector('.summary')?.textContent).toContain('Produit');
    expect(fixture.nativeElement.querySelector('.status-open')?.textContent).toContain('Ouverte');
    expect(fixture.nativeElement.querySelector('.summary .order-link')?.getAttribute('href')).toBe('/admin/orders/20');
    expect(fixture.nativeElement.querySelector('.back-link')?.getAttribute('href')).toBe('/admin/claims');
  });

  it('formats every Claim and historical OrderItem quantity with the shared formatter', async () => {
    await configure();
    const value = detail();
    api.getClaim.and.returnValue(of({
      ...value,
      claim: { ...value.claim, claimed_quantity: '5.000' },
      item: { ...value.item, productUnit: 'PIECE', orderedQuantity: '10.000' },
    }));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.summary-facts strong')?.textContent.trim()).toBe('5 PIECES');
    expect(definitionValue(fixture, '.claim-section', 'Quantité')).toBe('5 PIECES');
    expect(definitionValue(fixture, '.product-section', 'Quantité commandée')).toBe('10 PIECES');
  });

  it('preserves useful measured-unit precision through the shared formatter', async () => {
    await configure();
    const value = detail();
    api.getClaim.and.returnValue(of({
      ...value,
      claim: { ...value.claim, claimed_quantity: '1.500' },
      item: { ...value.item, productUnit: 'KG', orderedQuantity: '1.500' },
    }));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.summary-facts strong')?.textContent.trim()).toBe('1.5 KG');
    expect(definitionValue(fixture, '.claim-section', 'Quantité')).toBe('1.5 KG');
    expect(definitionValue(fixture, '.product-section', 'Quantité commandée')).toBe('1.5 KG');
  });

  for (const type of ['CREDIT_NOTE', 'REPLACEMENT'] as const) {
    it(`accepts with ${type}, preserves the comment and applies the response without a GET`, async () => {
      await configure();
      api.getClaim.and.returnValue(of(detail()));
      api.acceptClaim.and.returnValue(of(terminal('ACCEPTED', type, '  décision exacte  ')));
      const fixture = TestBed.createComponent(AdminClaimDetailPage);
      fixture.detectChanges();
      fixture.componentInstance.decisionForm.setValue({ outcome: type, comment: '  décision exacte  ' });
      fixture.componentInstance.accept();
      fixture.detectChanges();

      expect(api.acceptClaim).toHaveBeenCalledOnceWith('10', {
        outcome: { type }, decision_comment: '  décision exacte  ',
      });
      expect(api.getClaim).toHaveBeenCalledTimes(1);
      expect(fixture.nativeElement.textContent).toContain('Acceptée');
      expect(fixture.nativeElement.textContent).toContain(`Décision accordée : ${type === 'CREDIT_NOTE' ? 'Avoir' : 'Remplacement'}`);
      expect(fixture.nativeElement.textContent).toContain('Réclamation acceptée');
      expect(actions(fixture)).toEqual([]);
      const creditSection = fixture.nativeElement.querySelector('.credit-note');
      if (type === 'CREDIT_NOTE') {
        expect(creditSection?.textContent).toContain('Avoir accordé');
        expect(creditSection?.textContent).toContain('7.90 CHF');
        expect(creditSection?.textContent).toContain('0.01 CHF');
        expect(creditSection?.textContent).toContain('#42');
        expect(creditSection?.textContent).toContain('Admin #9');
        expect(creditSection?.textContent).toContain('15.09.2026 13:00');
        expect(creditSection?.textContent).toContain('Entreprise #6');
      } else {
        expect(creditSection).toBeNull();
      }
    });
  }

  it('renders an Individual Credit Note owner', async () => {
    await configure();
    const companyAccepted = terminal('ACCEPTED', 'CREDIT_NOTE', null);
    const accepted = { ...companyAccepted,
      creditNote: { ...companyAccepted.creditNote!, ownerUserId: '7', ownerCompanyId: null } };
    api.getClaim.and.returnValue(of(accepted));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.credit-note')?.textContent).toContain('Client #7');
  });

  for (const status of ['PENDING', 'PREPARED', 'DELIVERED'] as const) {
    it(`renders the ${status} Replacement snapshots, timeline and allowed action`, async () => {
      await configure();
      const value = terminal('ACCEPTED', 'REPLACEMENT', null);
      api.getClaim.and.returnValue(of({ ...value, replacement: replacement(status, status === 'DELIVERED' ? null : '31') }));
      const fixture = TestBed.createComponent(AdminClaimDetailPage);
      fixture.detectChanges();
      const section = fixture.nativeElement.querySelector('.replacement') as HTMLElement;
      expect(section.textContent).toContain(status === 'PENDING' ? 'À préparer' : status === 'PREPARED' ? 'Préparé' : 'Livré');
      expect(section.textContent).toContain('Produit');
      expect(section.textContent).toContain('REF');
      expect(section.textContent).toContain('5 PIECES');
      expect(section.textContent).toContain('Rue 1');
      expect(section.textContent).toContain('Remplacement créé');
      expect(section.textContent).not.toContain('StockMovement');
      if (status !== 'PENDING') {
        expect(section.textContent).toContain('18.09.2026');
        expect(section.textContent).toContain('Remplacement préparé');
        expect(section.textContent).toContain('Préparé par');
      }
      if (status === 'DELIVERED') {
        expect(section.textContent).toContain('Remplacement livré');
        expect(section.textContent).toContain('Livré par');
      }
      expect(replacementActions(fixture)).toEqual(status === 'PENDING' ? ['Préparer'] : status === 'PREPARED' ? ['Marquer livré'] : []);
    });
  }

  it('prepares once, disables the action and applies the returned Detail without reloading', async () => {
    await configure();
    const pendingDetail = terminal('ACCEPTED', 'REPLACEMENT', null);
    const preparedDetail = { ...pendingDetail, replacement: replacement('PREPARED') };
    const request = new Subject<AdminClaimDetail>();
    api.getClaim.and.returnValue(of(pendingDetail));
    api.prepareReplacement.and.returnValue(request);
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.prepareReplacement();
    fixture.componentInstance.prepareReplacement();
    fixture.detectChanges();
    expect(api.prepareReplacement).toHaveBeenCalledOnceWith('30');
    expect(button(fixture, 'Préparer').disabled).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('Mise à jour du remplacement');
    request.next(preparedDetail);
    fixture.detectChanges();
    expect(api.getClaim).toHaveBeenCalledTimes(1);
    expect(replacementActions(fixture)).toEqual(['Marquer livré']);
    expect(fixture.nativeElement.textContent).toContain('Remplacement préparé');
  });

  it('delivers once and applies the terminal response without reloading', async () => {
    await configure();
    const preparedDetail = { ...terminal('ACCEPTED', 'REPLACEMENT', null), replacement: replacement('PREPARED') };
    const deliveredDetail = { ...preparedDetail, replacement: replacement('DELIVERED') };
    const request = new Subject<AdminClaimDetail>();
    api.getClaim.and.returnValue(of(preparedDetail));
    api.deliverReplacement.and.returnValue(request);
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.deliverReplacement();
    fixture.componentInstance.deliverReplacement();
    expect(api.deliverReplacement).toHaveBeenCalledOnceWith('30');
    request.next(deliveredDetail);
    fixture.detectChanges();
    expect(api.getClaim).toHaveBeenCalledTimes(1);
    expect(replacementActions(fixture)).toEqual([]);
    expect(fixture.nativeElement.textContent).toContain('Remplacement livré');
  });

  it('keeps a PENDING Replacement retryable after insufficient stock without reloading', async () => {
    await configure();
    api.getClaim.and.returnValue(of(terminal('ACCEPTED', 'REPLACEMENT', null)));
    api.prepareReplacement.and.returnValue(throwError(() => new HttpErrorResponse({
      status: 409, error: { error: { code: 'replacement_insufficient_stock', detail: 'stock=0 SECRET' } },
    })));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.prepareReplacement();
    fixture.detectChanges();
    expect(api.getClaim).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.replacementPending()).toBeFalse();
    expect(fixture.componentInstance.detail()?.replacement?.status).toBe('PENDING');
    expect(fixture.nativeElement.textContent).toContain('Stock insuffisant pour préparer ce remplacement.');
    expect(fixture.nativeElement.textContent).not.toContain('SECRET');
    expect(button(fixture, 'Préparer').disabled).toBeFalse();
  });

  it('reloads exactly once after an invalid transition and applies the authoritative state', async () => {
    await configure();
    const pendingDetail = terminal('ACCEPTED', 'REPLACEMENT', null);
    const authoritative = { ...pendingDetail, replacement: replacement('PREPARED') };
    api.getClaim.and.returnValues(of(pendingDetail), of(authoritative));
    api.prepareReplacement.and.returnValue(throwError(() => new HttpErrorResponse({
      status: 409, error: { error: { code: 'invalid_replacement_transition', detail: 'SECRET' } },
    })));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.prepareReplacement();
    fixture.detectChanges();
    expect(api.getClaim).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Ce remplacement a déjà changé d’état.');
    expect(fixture.nativeElement.textContent).not.toContain('SECRET');
    expect(replacementActions(fixture)).toEqual(['Marquer livré']);
  });

  it('refuses without an outcome, preserves null comment and applies the terminal event', async () => {
    await configure();
    api.getClaim.and.returnValue(of(detail()));
    api.refuseClaim.and.returnValue(of(terminal('REFUSED', null, null)));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.refuse();
    fixture.detectChanges();

    expect(api.refuseClaim).toHaveBeenCalledOnceWith('10', { decision_comment: null });
    expect(api.getClaim).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.textContent).toContain('Refusée');
    expect(fixture.nativeElement.textContent).toContain('Réclamation refusée');
    expect(fixture.nativeElement.textContent).not.toContain('Décision accordée');
    expect(fixture.nativeElement.querySelector('.decision')?.textContent).toContain('Réclamation refusée');
    expect(fixture.nativeElement.querySelector('.status-refused')?.textContent).toContain('Refusée');
    expect(actions(fixture)).toEqual([]);
  });

  for (const [first, second] of [
    ['accept', 'accept'], ['refuse', 'refuse'], ['accept', 'refuse'], ['refuse', 'accept'],
  ] as const) {
    it(`blocks a pending ${first} followed by ${second}`, async () => {
      await configure();
      api.getClaim.and.returnValue(of(detail()));
      const pending = new Subject<AdminClaimDetail>();
      api.acceptClaim.and.returnValue(pending);
      api.refuseClaim.and.returnValue(pending);
      const fixture = TestBed.createComponent(AdminClaimDetailPage);
      fixture.detectChanges();
      fixture.componentInstance.decisionForm.controls.outcome.setValue('CREDIT_NOTE');

      fixture.componentInstance[first]();
      fixture.componentInstance[second]();
      fixture.detectChanges();

      expect(api.acceptClaim.calls.count() + api.refuseClaim.calls.count()).toBe(1);
      expect(button(fixture, 'Accepter').disabled).toBeTrue();
      expect(button(fixture, 'Refuser').disabled).toBeTrue();
      expect(fixture.nativeElement.textContent).toContain('Enregistrement de la décision');
    });
  }

  it('keeps an OPEN claim retryable after a controlled mutation error without leaking details', async () => {
    await configure();
    api.getClaim.and.returnValue(of(detail()));
    api.acceptClaim.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500, error: { secret: 'SQL SECRET' } })),
      of(terminal('ACCEPTED', 'CREDIT_NOTE', null)),
    );
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.decisionForm.controls.outcome.setValue('CREDIT_NOTE');
    fixture.componentInstance.accept();
    fixture.detectChanges();

    expect(fixture.componentInstance.decisionPending()).toBeFalse();
    expect(fixture.nativeElement.textContent).toContain('Impossible d’enregistrer la décision');
    expect(fixture.nativeElement.textContent).not.toContain('SQL SECRET');
    expect(actions(fixture)).toEqual(['Accepter', 'Refuser']);

    fixture.componentInstance.accept();
    fixture.detectChanges();
    expect(api.acceptClaim).toHaveBeenCalledTimes(2);
    expect(actions(fixture)).toEqual([]);
  });

  it('keeps the OPEN claim actionable without reloading after a Credit Note amount-too-small error', async () => {
    await configure();
    api.getClaim.and.returnValue(of(detail()));
    api.acceptClaim.and.returnValues(
      throwError(() => new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'credit_note_amount_too_small', detail: 'SECRET' } },
      })),
      of(terminal('ACCEPTED', 'REPLACEMENT', null)),
    );
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.decisionForm.controls.outcome.setValue('CREDIT_NOTE');
    fixture.componentInstance.accept();
    fixture.detectChanges();

    expect(fixture.componentInstance.decisionPending()).toBeFalse();
    expect(fixture.componentInstance.detail()?.claim.status).toBe('OPEN');
    expect(fixture.nativeElement.textContent).toContain('Le montant de cette réclamation est insuffisant pour créer un avoir.');
    expect(fixture.nativeElement.textContent).not.toContain('SECRET');
    expect(api.getClaim).toHaveBeenCalledTimes(1);
    expect(actions(fixture)).toEqual(['Accepter', 'Refuser']);

    fixture.componentInstance.decisionForm.controls.outcome.setValue('REPLACEMENT');
    fixture.componentInstance.accept();
    fixture.detectChanges();
    expect(api.acceptClaim).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Décision accordée : Remplacement');
    expect(fixture.nativeElement.querySelector('.credit-note')).toBeNull();
  });

  it('reloads once after claim_already_resolved and applies the authoritative terminal detail', async () => {
    await configure();
    api.getClaim.and.returnValues(of(detail()), of(terminal('ACCEPTED', 'REPLACEMENT', 'déjà traité')));
    api.refuseClaim.and.returnValue(throwError(() => new HttpErrorResponse({
      status: 409, error: { error: { code: 'claim_already_resolved', detail: 'SECRET' } },
    })));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.refuse();
    fixture.detectChanges();

    expect(api.getClaim).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Cette réclamation a déjà été traitée.');
    expect(fixture.nativeElement.textContent).toContain('Décision accordée : Remplacement');
    expect(fixture.nativeElement.textContent).not.toContain('SECRET');
    expect(actions(fixture)).toEqual([]);
  });

  it('does not continue to present the claim as OPEN when the conflict reload fails', async () => {
    await configure();
    api.getClaim.and.returnValues(of(detail()), throwError(() => new HttpErrorResponse({ status: 500 })));
    api.refuseClaim.and.returnValue(throwError(() => new HttpErrorResponse({
      status: 409, error: { error: { code: 'claim_already_resolved' } },
    })));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.refuse();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Cette réclamation a déjà été traitée.');
    expect(actions(fixture)).toEqual([]);
  });

  it('classifies outcome and comment validation errors while preserving retry', async () => {
    await configure();
    api.getClaim.and.returnValue(of(detail()));
    api.acceptClaim.and.returnValue(throwError(() => new HttpErrorResponse({
      status: 400, error: { error: { code: 'invalid_outcome' } },
    })));
    api.refuseClaim.and.returnValue(throwError(() => new HttpErrorResponse({
      status: 400, error: { error: { code: 'invalid_decision_comment' } },
    })));
    const fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    fixture.componentInstance.decisionForm.controls.outcome.setValue('CREDIT_NOTE');
    fixture.componentInstance.accept();
    expect(fixture.componentInstance.decisionError()).toContain('Avoir ou Remplacement');
    fixture.componentInstance.refuse();
    expect(fixture.componentInstance.decisionError()).toContain('commentaire');
    expect(fixture.componentInstance.decisionPending()).toBeFalse();
  });

  for (const status of ['ACCEPTED', 'REFUSED'] as const) {
    it(`does not render decision buttons for an initially ${status} claim`, async () => {
      await configure();
      api.getClaim.and.returnValue(of(terminal(status, status === 'ACCEPTED' ? 'CREDIT_NOTE' : null, '')));
      const fixture = TestBed.createComponent(AdminClaimDetailPage);
      fixture.detectChanges();
      expect(actions(fixture)).toEqual([]);
      if (status === 'ACCEPTED') expect(fixture.nativeElement.textContent).toContain('Décision accordée : Avoir');
    });
  }

  it('handles invalid ID, 404, load error and retry without leaking details', async () => {
    await configure('01');
    let fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    expect(api.getClaim).not.toHaveBeenCalled();
    expect(fixture.nativeElement.textContent).toContain('introuvable');

    TestBed.resetTestingModule();
    await configure();
    api.getClaim.and.returnValues(throwError(() => new Error('SECRET')), of(detail()));
    fixture = TestBed.createComponent(AdminClaimDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger');
    expect(fixture.nativeElement.textContent).not.toContain('SECRET');
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Réclamation 10');

    api.getClaim.and.returnValue(throwError(() => new HttpErrorResponse({ status: 404 })));
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('introuvable');
  });
});

function button(fixture: ComponentFixture<AdminClaimDetailPage>, label: string): HTMLButtonElement {
  const result = Array.from(fixture.nativeElement.querySelectorAll('button') as NodeListOf<HTMLButtonElement>)
    .find((candidate) => candidate.textContent?.trim() === label);
  if (!result) throw new Error(`Missing button ${label}`);
  return result;
}

function actions(fixture: ComponentFixture<AdminClaimDetailPage>): string[] {
  return Array.from(fixture.nativeElement.querySelectorAll('.decision-actions button') as NodeListOf<HTMLButtonElement>)
    .map((candidate) => candidate.textContent?.trim() ?? '');
}

function replacementActions(fixture: ComponentFixture<AdminClaimDetailPage>): string[] {
  return Array.from(fixture.nativeElement.querySelectorAll('.replacement-actions button') as NodeListOf<HTMLButtonElement>)
    .map((candidate) => candidate.textContent?.trim() ?? '');
}

function definitionValue(fixture: ComponentFixture<AdminClaimDetailPage>, section: string, label: string): string {
  const rows = Array.from(fixture.nativeElement.querySelectorAll(`${section} dl > div`) as NodeListOf<HTMLElement>);
  const row = rows.find((candidate) => candidate.querySelector('dt')?.textContent?.trim() === label);
  return row?.querySelector('dd')?.textContent?.trim() ?? '';
}

function detail(): AdminClaimDetail {
  return {
    claim: {
      id: '10', order_id: '20', order_item_id: '30', reason: 'OTHER', description: 'Description',
      status: 'OPEN', claimed_quantity: '1.000', created_by_admin_user_id: '9',
      createdAt: new Date('2026-09-15T10:00:00Z'), updatedAt: new Date('2026-09-15T10:00:00Z'),
      resolvedAt: null, resolved_by_admin_user_id: null, decision_comment: null,
    },
    order: { number: 'FS-1', customerUserId: '7', companyId: '6', createdByUserId: '8', customerNumber: 'C1', customerName: 'Société Test', customerEmail: null, customerPhone: null },
    item: { productReference: 'REF', productName: 'Produit', productDetail: 'Détail historique', productOrigin: 'CH', productUnit: 'PIECE', orderedQuantity: '2.000', unitPriceCents: 500, vatRate: '2.60', lineHTExactCents: '1000.000', lineTotalCents: '1000' },
    events: [{ id: '1', claimId: '10', eventType: 'CREATED', createdByAdminUserId: '9', createdAt: new Date('2026-09-15T10:00:00Z') }],
    outcome: null, creditNote: null, replacement: null,
  };
}

function terminal(status: 'ACCEPTED' | 'REFUSED', type: AdminClaimOutcomeType | null, comment: string | null): AdminClaimDetail {
  return {
    ...detail(),
    claim: { ...detail().claim, status, resolvedAt: new Date('2026-09-15T11:00:00Z'), resolved_by_admin_user_id: '9', decision_comment: comment },
    events: [...detail().events, { id: '2', claimId: '10', eventType: status, createdByAdminUserId: '9', createdAt: new Date('2026-09-15T11:00:00Z') }],
    outcome: type === null ? null : { id: '40', claimId: '10', type, createdByAdminUserId: '9', createdAt: new Date('2026-09-15T11:00:00Z') },
    creditNote: type === 'CREDIT_NOTE' ? {
      id: '41', claimOutcomeId: '40', sourceInvoiceId: '42', ownerUserId: null, ownerCompanyId: '6',
      initialAmountCents: '790', remainingAmountCents: '1', createdByAdminUserId: '9',
      createdAt: new Date('2026-09-15T11:00:00Z'),
    } : null,
    replacement: type === 'REPLACEMENT' ? replacement('PENDING') : null,
  };
}

function replacement(status: 'PENDING' | 'PREPARED' | 'DELIVERED', productId: string | null = '31') {
  const prepared = status !== 'PENDING';
  const delivered = status === 'DELIVERED';
  return {
    id: '30', claimOutcomeId: '40', productId, productReference: 'REF', productName: 'Produit', productUnit: 'PIECE' as const,
    quantity: '5.000', deliveryAddress: 'Rue 1', deliveryPostalCode: '1000', deliveryLocality: 'Lausanne', deliveryCountry: 'CH', status,
    plannedDeliveryDate: prepared ? '2026-09-18' : null, createdByAdminUserId: '9', createdAt: new Date('2026-09-15T11:00:00Z'),
    updatedAt: new Date(delivered ? '2026-09-17T11:00:00Z' : prepared ? '2026-09-16T11:00:00Z' : '2026-09-15T11:00:00Z'),
    preparedByAdminUserId: prepared ? '9' : null, preparedAt: prepared ? new Date('2026-09-16T11:00:00Z') : null,
    deliveredByAdminUserId: delivered ? '9' : null, deliveredAt: delivered ? new Date('2026-09-17T11:00:00Z') : null,
    events: [{ id: '31', replacementId: '30', eventType: 'CREATED' as const, adminUserId: '9', createdAt: new Date('2026-09-15T11:00:00Z') },
      ...(prepared ? [{ id: '32', replacementId: '30', eventType: 'PREPARED' as const, adminUserId: '9', createdAt: new Date('2026-09-16T11:00:00Z') }] : []),
      ...(delivered ? [{ id: '33', replacementId: '30', eventType: 'DELIVERED' as const, adminUserId: '9', createdAt: new Date('2026-09-17T11:00:00Z') }] : [])],
  };
}
