import { HttpErrorResponse } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import {
  AdminProductImportPlanDto,
  AdminProductImportResult,
  AdminProductImportV1Plan,
  AdminProductImportV2Result,
  AdminProductImportV2ValidationPlan,
} from '../../data-access/admin-products-api.models';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminProductImportPage, productImportIdempotencyKey } from './admin-product-import';

// The file text remains opaque to Angular: controlled reads drive dry-run validation, preview invalidation and the V2 idempotency workflow without frontend JSON parsing.
describe('AdminProductImportPage', () => {
  let api: jasmine.SpyObj<AdminProductsApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', ['validateProductsImport', 'importProducts']);
    await TestBed.configureTestingModule({
      imports: [AdminProductImportPage],
      providers: [
        provideRouter([]),
        { provide: ActivatedRoute, useValue: { snapshot: { queryParamMap: convertToParamMap({ customer_type: 'COMPANY' }) } } },
        { provide: AdminProductsApiService, useValue: api },
      ],
    }).compileComponents();
  });

  it('renders the accessible V1-compatible file workflow', () => {
    const fixture = create();
    expect(fixture.nativeElement.querySelector('h1')?.textContent).toContain('Importer des produits JSON');
    expect(fixture.nativeElement.querySelector('input[type="file"]')?.accept).toBe('application/json,.json');
    expect(fixture.nativeElement.querySelector('textarea')).toBeNull();
    expect(fixture.nativeElement.querySelector('.back-link')?.getAttribute('href')).toContain('customer_type=COMPANY');
  });

  it('rejects empty and oversized files locally and ignores stale reads', async () => {
    const fixture = create();
    await choose(fixture, new File([], 'empty.json', { type: 'application/json' }));
    expect(fixture.componentInstance.localError()).toContain('vide');
    await choose(fixture, fileDouble('large.json', 8 * 1024 * 1024 + 1, () => Promise.resolve('{}')));
    expect(fixture.componentInstance.localError()).toContain('8 Mio');
    let resolveFirst: (value: string) => void = () => undefined;
    const first = choose(fixture, fileDouble('first.json', 10, () => new Promise((resolve) => { resolveFirst = resolve; })));
    await choose(fixture, fileDouble('second.json', 11, () => Promise.resolve('{"second":true}')));
    resolveFirst('{"first":true}');
    await first;
    expect(fixture.componentInstance.selectedContent()).toBe('{"second":true}');
    expect(api.validateProductsImport).not.toHaveBeenCalled();
  });

  it('keeps the V1 summary, preview limit, labels and confirmation behavior', async () => {
    const changes = Array.from({ length: 26 }, (_, index) => ({ id: `${index + 1}`, reference: `REF-${index + 1}`, fields: ['name', 'publications[COMPANY].price_cents', 'future_field'] }));
    const result = v1({ total: 26, updated: 26, unchanged: 0 }, changes);
    api.validateProductsImport.and.returnValue(of(result));
    api.importProducts.and.returnValue(of(result));
    const fixture = create();
    await validate(fixture, ' {"schema_version":1} ');
    expect(api.validateProductsImport).toHaveBeenCalledOnceWith(' {"schema_version":1} ');
    expect(fixture.nativeElement.querySelectorAll('.summary dd')[1].textContent).toContain('26');
    expect(fixture.nativeElement.querySelectorAll('.change-list>li').length).toBe(25);
    expect(fixture.nativeElement.textContent).toContain('Prix HT — Entreprises');
    expect(fixture.nativeElement.textContent).toContain('future_field');
    fixture.componentInstance.showMoreChanges(); fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.change-list>li').length).toBe(26);
    fixture.componentInstance.requestImport({ currentTarget: document.createElement('button') } as unknown as Event); fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alertdialog"]')?.textContent).toContain('26 produits seront modifiés');
    fixture.componentInstance.confirmImport();
    expect(api.importProducts).toHaveBeenCalledOnceWith(' {"schema_version":1} ');
  });

  it('renders V2 create/update summaries, audiences and mixed previews', async () => {
    api.validateProductsImport.and.returnValue(of(v2()));
    const fixture = create();
    await validate(fixture, '{"schema_version":2,"é":"✓"}');
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('À créer'); expect(text).toContain('À modifier'); expect(text).toContain('Inchangés');
    expect(text).toContain('Produit créé'); expect(text).toContain('Identifiant d’import : create-1');
    expect(text).toMatch(/Particuliers\s+·\s+Entreprises/); expect(text).toContain('Modifications');
    expect(fixture.componentInstance.canImport()).toBeTrue();
    expect(fixture.componentInstance.idempotencyKey()).toBe(await productImportIdempotencyKey('{"schema_version":2,"é":"✓"}'));
  });

  it('treats created-only as actionable, zero-action as inert, and states stock rules separately', async () => {
    api.validateProductsImport.and.returnValues(
      of(v2({ total: 1, created: 1, updated: 0, unchanged: 0 }, [{ operation: 'create', importId: 'only', name: 'Nouveau', customerTypes: ['INDIVIDUAL'] }])),
      of(v2({ total: 1, created: 0, updated: 0, unchanged: 1 }, [])),
    );
    const fixture = create();
    await validate(fixture, 'create');
    expect(fixture.componentInstance.canImport()).toBeTrue();
    fixture.componentInstance.requestImport({ currentTarget: document.createElement('button') } as unknown as Event); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]')?.textContent;
    expect(dialog).toContain('1 produit sera créé');
    expect(dialog).toContain('nouveaux produits commencent avec un stock nul');
    fixture.componentInstance.cancelImport();
    await choose(fixture, new File(['zero'], 'zero.json', { type: 'application/json' }));
    fixture.componentInstance.validateFile(); await fixture.whenStable(); fixture.detectChanges();
    expect(fixture.componentInstance.canImport()).toBeFalse();
    expect(fixture.nativeElement.textContent).toContain('Aucune modification à appliquer');
  });

  it('uses exact-content SHA-256 keys and changes them only with content', async () => {
    const a = await productImportIdempotencyKey('é\n{"x":1}');
    expect(a).toBe(await productImportIdempotencyKey('é\n{"x":1}'));
    expect(a).not.toBe(await productImportIdempotencyKey('e\n{"x":1}'));
    expect(a).toMatch(/^product-import-v2-[0-9a-f]{64}$/);
  });

  // Retrying the unchanged import is the same logical operation: both its exact text and derived idempotency key remain stable.
  it('sends exact V2 content and stable key, including a manual network retry', async () => {
    api.validateProductsImport.and.returnValue(of(v2()));
    api.importProducts.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 0 })),
      of(v2Result()),
    );
    const fixture = create();
    const content = ' {"schema_version":2,"name":"Été"}\n';
    await validate(fixture, content);
    const key = fixture.componentInstance.idempotencyKey()!;
    importNow(fixture);
    expect(fixture.componentInstance.idempotencyKey()).toBe(key);
    expect(fixture.nativeElement.textContent).toContain('Réessayez');
    importNow(fixture);
    expect(api.importProducts.calls.allArgs()).toEqual([[content, key], [content, key]]);
    fixture.detectChanges(); await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('NEW-001 · ID 9007199254740993');
  });

  it('clears the V2 key and results when replacing the file', async () => {
    api.validateProductsImport.and.returnValue(of(v2()));
    const fixture = create();
    await validate(fixture, 'first');
    expect(fixture.componentInstance.idempotencyKey()).not.toBeNull();
    await choose(fixture, new File(['second'], 'second.json', { type: 'application/json' }));
    expect(fixture.componentInstance.idempotencyKey()).toBeNull();
    expect(fixture.componentInstance.validationResult()).toBeNull();
  });

  it('requires explicit revalidation after stale 409 and never retries PUT automatically', async () => {
    api.validateProductsImport.and.returnValue(of(v2()));
    api.importProducts.and.returnValue(throwError(() => new HttpErrorResponse({ status: 409, error: v2Dto(false) })));
    const fixture = create(); await validate(fixture, 'stale'); importNow(fixture); fixture.detectChanges();
    expect(api.importProducts).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.textContent).toContain('Revalidez le fichier');
    fixture.componentInstance.revalidateFile(); await fixture.whenStable();
    expect(api.validateProductsImport).toHaveBeenCalledTimes(2);
    expect(api.importProducts).toHaveBeenCalledTimes(1);
  });

  it('separates idempotency conflict from stale conflict without automatic retry', async () => {
    api.validateProductsImport.and.returnValue(of(v2()));
    api.importProducts.and.returnValue(throwError(() => new HttpErrorResponse({ status: 409, error: { error: { code: 'idempotency_conflict' } } })));
    const fixture = create(); await validate(fixture, 'conflict'); importNow(fixture); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('clé de sécurité');
    expect(fixture.nativeElement.textContent).not.toContain('Revalider le fichier');
    expect(api.importProducts).toHaveBeenCalledTimes(1);
  });

  it('renders structured validation failures and controlled transport errors', async () => {
    api.validateProductsImport.and.returnValue(throwError(() => new HttpErrorResponse({ status: 422, error: v1Dto(false, { errors: [{ path: 'products[0].name', code: 'invalid_value', message: 'Valeur produit invalide.' }], errors_truncated: true }) })));
    const fixture = create(); await choose(fixture, new File(['{}'], 'bad.json', { type: 'application/json' })); fixture.componentInstance.validateFile(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Valeur produit invalide.');
    expect(fixture.nativeElement.textContent).toContain('D’autres erreurs existent');
    expect(fixture.componentInstance.canImport()).toBeFalse();
  });

  it('navigates with only exact created/updated counters for V1 and V2', () => {
    const fixture = create(); const router = TestBed.inject(Router); const navigate = spyOn(router, 'navigate').and.resolveTo(true);
    fixture.componentInstance.finalResult.set(v1({ total: 3, updated: 2, unchanged: 1 })); fixture.componentInstance.returnAfterSuccess();
    expect(navigate).toHaveBeenCalledWith(['/admin/products'], { queryParams: { customer_type: 'COMPANY' }, state: { productsImportResult: { created: 0, updated: 2 } } });
    fixture.componentInstance.finalResult.set(v2Result()); fixture.componentInstance.returnAfterSuccess();
    expect(navigate).toHaveBeenCalledWith(['/admin/products'], { queryParams: { customer_type: 'COMPANY' }, state: { productsImportResult: { created: 1, updated: 1 } } });
  });

  function create(): ComponentFixture<AdminProductImportPage> { const fixture = TestBed.createComponent(AdminProductImportPage); fixture.detectChanges(); return fixture; }
});

async function validate(fixture: ComponentFixture<AdminProductImportPage>, content: string): Promise<void> {
  await choose(fixture, new File([content], 'products.json', { type: 'application/json' }));
  fixture.componentInstance.validateFile();
  await fixture.whenStable();
  fixture.detectChanges();
}
function importNow(fixture: ComponentFixture<AdminProductImportPage>): void { fixture.componentInstance.requestImport({ currentTarget: document.createElement('button') } as unknown as Event); fixture.componentInstance.confirmImport(); fixture.detectChanges(); }
async function choose(fixture: ComponentFixture<AdminProductImportPage>, file: File): Promise<void> { const input = fixture.nativeElement.querySelector('input[type="file"]') as HTMLInputElement; Object.defineProperty(input, 'files', { configurable: true, value: { length: 1, item: () => file } }); await fixture.componentInstance.selectFile({ target: input } as unknown as Event); fixture.detectChanges(); }
function fileDouble(name: string, size: number, text: () => Promise<string>): File { return { name, size, type: 'application/json', text } as unknown as File; }
function v1(summary = { total: 0, updated: 0, unchanged: 0 }, changes: AdminProductImportV1Plan['changes'] = []): AdminProductImportV1Plan { return { schemaVersion: 1, valid: true, summary, changes, errors: [], errorsTruncated: false }; }
function v2(summary = { total: 3, created: 1, updated: 1, unchanged: 1 }, operations: AdminProductImportV2ValidationPlan['operations'] = [{ operation: 'create', importId: 'create-1', name: 'Produit créé', customerTypes: ['INDIVIDUAL', 'COMPANY'] }, { operation: 'update', id: '7', reference: 'REF-7', fields: ['name'] }]): AdminProductImportV2ValidationPlan { return { schemaVersion: 2, valid: true, summary, operations, errors: [], errorsTruncated: false }; }
function v2Result(): AdminProductImportV2Result { return { schemaVersion: 2, valid: true, summary: { total: 2, created: 1, updated: 1, unchanged: 0 }, operations: [{ operation: 'create', importId: 'create-1', id: '9007199254740993', reference: 'NEW-001', name: 'Produit créé', customerTypes: ['INDIVIDUAL', 'COMPANY'] }, { operation: 'update', id: '7', reference: 'REF-7', fields: ['name'] }], errors: [], errorsTruncated: false }; }
function v1Dto(valid: boolean, overrides: Partial<AdminProductImportPlanDto> = {}): AdminProductImportPlanDto { return { valid, summary: { total: 0, updated: 0, unchanged: 0 }, changes: [], errors: [], errors_truncated: false, ...overrides } as AdminProductImportPlanDto; }
function v2Dto(valid: boolean): AdminProductImportPlanDto { return { valid, summary: { total: 1, created: 0, updated: 1, unchanged: 0 }, operations: [], errors: [], errors_truncated: false }; }
