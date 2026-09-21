import { HttpErrorResponse } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { AdminProductImportPlan, AdminProductImportPlanDto } from '../../data-access/admin-products-api.models';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminProductImportPage } from './admin-product-import';

describe('AdminProductImportPage', () => {
  let api: jasmine.SpyObj<AdminProductsApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', [
      'validateProductsImport',
      'importProducts',
    ]);
    await TestBed.configureTestingModule({
      imports: [AdminProductImportPage],
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: convertToParamMap({ customer_type: 'COMPANY' }) } },
        },
        { provide: AdminProductsApiService, useValue: api },
      ],
    }).compileComponents();
  });

  it('renders the dedicated accessible file workflow and preserves the audience return link', () => {
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('h1').length).toBe(1);
    expect(fixture.nativeElement.querySelector('h1')?.textContent).toContain('Importer des produits JSON');
    expect(fixture.nativeElement.querySelector('h2')?.textContent).toContain('Fichier JSON');
    const input = fixture.nativeElement.querySelector('input[type="file"]') as HTMLInputElement;
    expect(input.accept).toBe('application/json,.json');
    expect(fixture.nativeElement.querySelector('textarea')).toBeNull();
    expect(fixture.nativeElement.querySelector('.back-link')?.getAttribute('href')).toContain('customer_type=COMPANY');
  });

  it('rejects empty and oversized files locally without validation HTTP', async () => {
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    await choose(fixture, new File([], 'empty.json', { type: 'application/json' }));
    expect(fixture.componentInstance.localError()).toContain('vide');
    expect(api.validateProductsImport).not.toHaveBeenCalled();

    const oversized = fileDouble('large.json', 8 * 1024 * 1024 + 1, () => Promise.resolve('{}'));
    await choose(fixture, oversized);
    expect(fixture.componentInstance.localError()).toContain('8 Mio');
    expect(api.validateProductsImport).not.toHaveBeenCalled();
  });

  it('ignores a stale File.text result after a newer selection', async () => {
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    let resolveFirst: (value: string) => void = () => undefined;
    const firstContent = new Promise<string>((resolve) => { resolveFirst = resolve; });
    const first = fileDouble('first.json', 10, () => firstContent);
    const second = fileDouble('second.json', 11, () => Promise.resolve('{"second":true}'));

    const pendingFirst = choose(fixture, first);
    await choose(fixture, second);
    resolveFirst('{"first":true}');
    await pendingFirst;

    expect(fixture.componentInstance.selectedFile()?.name).toBe('second.json');
    expect(fixture.componentInstance.selectedContent()).toBe('{"second":true}');
  });

  it('validates the exact file content, maps labels and initially limits changes to 25', async () => {
    const changes = Array.from({ length: 26 }, (_, index) => ({
      id: String(index + 1), reference: `REF-${index + 1}`,
      fields: ['name', 'publications[COMPANY].price_cents', 'future_field'],
    }));
    api.validateProductsImport.and.returnValue(of(plan({ total: 26, updated: 26, unchanged: 0 }, changes)));
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    await choose(fixture, new File([' {"schema_version":1} '], 'products.json', { type: 'application/json' }));
    fixture.componentInstance.validateFile();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(api.validateProductsImport).toHaveBeenCalledOnceWith(' {"schema_version":1} ');
    expect(fixture.componentInstance.validatedContent()).toBe(' {"schema_version":1} ');
    expect(fixture.nativeElement.querySelectorAll('.change-list>li').length).toBe(25);
    expect(fixture.nativeElement.textContent).toContain('Prix HT — Entreprises');
    expect(fixture.nativeElement.textContent).toContain('Champ du produit');
    expect(fixture.nativeElement.textContent).toContain('future_field');
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('#validation-title'));

    fixture.componentInstance.showMoreChanges();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.change-list>li').length).toBe(26);
  });

  it('renders a structured invalid plan and the truncation warning without enabling Import', async () => {
    const invalid = planDto(false, {
      summary: { total: 1, updated: 0, unchanged: 0 },
      errors: [{ path: 'products[0].name', code: 'invalid_value', message: 'Valeur produit invalide.' }],
      errors_truncated: true,
    });
    api.validateProductsImport.and.returnValue(throwError(() => new HttpErrorResponse({ status: 422, error: invalid })));
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    await choose(fixture, new File(['{}'], 'invalid.json', { type: 'application/json' }));
    fixture.componentInstance.validateFile();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(fixture.nativeElement.querySelector('.errors-panel')?.textContent).toContain('Valeur produit invalide.');
    expect(fixture.nativeElement.querySelector('.errors-panel')?.textContent).toContain('products[0].name');
    expect(fixture.nativeElement.textContent).toContain('D’autres erreurs existent');
    expect(fixture.nativeElement.textContent).not.toContain('Importer les modifications');
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('#validation-title'));
  });

  it('requires confirmation, restores focus on Escape and sends only the validated content once', async () => {
    const final = plan({ total: 1, updated: 1, unchanged: 0 }, [{ id: '1', reference: 'REF', fields: ['name'] }]);
    api.validateProductsImport.and.returnValue(of(final));
    const response = new Subject<AdminProductImportPlan>();
    api.importProducts.and.returnValue(response);
    const fixture = TestBed.createComponent(AdminProductImportPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    await choose(fixture, new File(['{"exact":true}'], 'products.json', { type: 'application/json' }));
    fixture.componentInstance.validateFile();
    fixture.detectChanges();
    await fixture.whenStable();
    const trigger = fixture.nativeElement.querySelector('.import-action button') as HTMLButtonElement;

    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.querySelector('[cdkFocusInitial]')?.textContent).toContain('Annuler');
    expect(document.activeElement).toBe(dialog.querySelector('[cdkFocusInitial]'));
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.activeElement).toBe(trigger);
    expect(api.importProducts).not.toHaveBeenCalled();

    trigger.click();
    fixture.detectChanges();
    fixture.componentInstance.confirmImport();
    fixture.componentInstance.confirmImport();
    expect(api.importProducts).toHaveBeenCalledOnceWith('{"exact":true}');
    response.next(final);
    response.complete();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('#final-title')?.textContent).toContain('Résultat de l’import');
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('#final-title'));
  });

  it('handles an Import 409 with explicit POST revalidation and never retries PUT automatically', async () => {
    const valid = plan({ total: 1, updated: 1, unchanged: 0 }, [{ id: '1', reference: 'REF', fields: ['name'] }]);
    const stale = planDto(false, {
      summary: { total: 1, updated: 1, unchanged: 0 },
      errors: [{ path: 'products[0].expected_updated_at', code: 'stale_product', message: 'Le produit a été modifié.' }],
    });
    api.validateProductsImport.and.returnValue(of(valid));
    api.importProducts.and.returnValue(throwError(() => new HttpErrorResponse({ status: 409, error: stale })));
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    await choose(fixture, new File(['{}'], 'products.json', { type: 'application/json' }));
    fixture.componentInstance.validateFile();
    fixture.componentInstance.requestImport({ currentTarget: document.createElement('button') } as unknown as Event);
    fixture.componentInstance.confirmImport();
    fixture.detectChanges();

    expect(api.importProducts).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.textContent).toContain('Le catalogue a changé depuis la validation');
    fixture.componentInstance.revalidateFile();
    expect(api.validateProductsImport).toHaveBeenCalledTimes(2);
    expect(api.importProducts).toHaveBeenCalledTimes(1);
  });

  it('maps transport validation failures to controlled messages', async () => {
    for (const [status, expected] of [[400, 'invalide'], [413, '8 Mio'], [415, 'format JSON'], [500, 'Impossible de valider']] as const) {
      api.validateProductsImport.and.returnValue(throwError(() => new HttpErrorResponse({ status })));
      const fixture = TestBed.createComponent(AdminProductImportPage);
      fixture.detectChanges();
      await choose(fixture, new File(['{}'], `status-${status}.json`, { type: 'application/json' }));
      fixture.componentInstance.validateFile();
      fixture.detectChanges();
      expect(fixture.nativeElement.querySelector('.request-error')?.textContent).toContain(expected);
    }
  });

  it('clears every previous result when another file is selected', async () => {
    api.validateProductsImport.and.returnValue(of(plan({ total: 1, updated: 1, unchanged: 0 }, [{ id: '1', reference: 'REF', fields: ['name'] }])));
    const fixture = TestBed.createComponent(AdminProductImportPage);
    fixture.detectChanges();
    await choose(fixture, new File(['{"first":true}'], 'first.json', { type: 'application/json' }));
    fixture.componentInstance.validateFile();
    expect(fixture.componentInstance.validationResult()).not.toBeNull();
    await choose(fixture, new File(['{"second":true}'], 'second.json', { type: 'application/json' }));
    expect(fixture.componentInstance.validationResult()).toBeNull();
    expect(fixture.componentInstance.finalResult()).toBeNull();
    expect(fixture.componentInstance.validatedContent()).toBeNull();
  });

  it('returns with only the imported count and audience in navigation state', () => {
    const fixture = TestBed.createComponent(AdminProductImportPage);
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigate').and.resolveTo(true);
    fixture.componentInstance.finalResult.set(plan({ total: 3, updated: 2, unchanged: 1 }));
    fixture.componentInstance.returnAfterSuccess();
    expect(navigate).toHaveBeenCalledOnceWith(['/admin/products'], {
      queryParams: { customer_type: 'COMPANY' },
      state: { productsImported: 2 },
    });
  });
});

async function choose(fixture: ComponentFixture<AdminProductImportPage>, file: File): Promise<void> {
  const input = fixture.nativeElement.querySelector('input[type="file"]') as HTMLInputElement;
  Object.defineProperty(input, 'files', { configurable: true, value: { length: 1, item: () => file } });
  await fixture.componentInstance.selectFile({ target: input } as unknown as Event);
  fixture.detectChanges();
}

function fileDouble(name: string, size: number, text: () => Promise<string>): File {
  return { name, size, type: 'application/json', text } as unknown as File;
}

function plan(
  summary = { total: 0, updated: 0, unchanged: 0 },
  changes: AdminProductImportPlan['changes'] = [],
): AdminProductImportPlan {
  return { valid: true, summary, changes, errors: [], errorsTruncated: false };
}

function planDto(
  valid: boolean,
  overrides: Partial<AdminProductImportPlanDto> = {},
): AdminProductImportPlanDto {
  return {
    valid,
    summary: { total: 0, updated: 0, unchanged: 0 },
    changes: [],
    errors: [],
    errors_truncated: false,
    ...overrides,
  };
}
