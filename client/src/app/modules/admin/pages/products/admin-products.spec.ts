import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';

import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminProductsPage } from './admin-products';

describe('AdminProductsPage', () => {
  let api: jasmine.SpyObj<AdminProductsApiService>;
  let queryParams: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  let route: {
    queryParamMap: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
    snapshot: { queryParamMap: ReturnType<typeof convertToParamMap> };
  };

  afterEach(() => document.querySelectorAll('app-admin-products').forEach((element) => element.remove()));

  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', [
      'list',
      'taxonomy',
      'activateProduct',
      'deactivateProduct',
      'unpublished',
      'publishExisting',
    ]);
    api.taxonomy.and.returnValue(of({ categories: [{ id: '1', name: 'Inactive Cat', active: false }], subcategories: [{ id: '2', categoryId: '1', name: 'Inactive Sub', active: false }] }));
    api.list.and.returnValue(of({ items: [product(null), product('0.000')], page: 1, limit: 40, total: 41n }));
    queryParams = new BehaviorSubject(convertToParamMap({}));
    route = { queryParamMap: queryParams, snapshot: { queryParamMap: convertToParamMap({}) } };
    await TestBed.configureTestingModule({ imports: [AdminProductsPage], providers: [provideRouter([]), { provide: ActivatedRoute, useValue: route }, { provide: AdminProductsApiService, useValue: api }] }).compileComponents();
  });

  it('exposes and switches the selected Catalogue audience through the existing URL state', fakeAsync(() => {
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(AdminProductsPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();

    const options = () =>
      [...fixture.nativeElement.querySelectorAll('.audience-option')] as HTMLButtonElement[];
    expect(options().map((option) => option.textContent?.trim())).toEqual([
      'Particuliers',
      'Entreprises',
    ]);
    expect(options()[0].getAttribute('aria-pressed')).toBe('true');
    expect(options()[1].getAttribute('aria-pressed')).toBe('false');
    expect(options()[0].parentElement?.getAttribute('role')).toBe('group');
    expect(options()[0].parentElement?.getAttribute('aria-labelledby')).toBe(
      'products-audience-label',
    );
    expect(getComputedStyle(options()[0]).backgroundColor).toBe('rgb(49, 92, 69)');
    expect(getComputedStyle(options()[0]).color).toBe('rgb(255, 255, 255)');
    expect(getComputedStyle(options()[1]).backgroundColor).toBe('rgb(248, 250, 247)');
    options()[1].focus();
    expect(document.activeElement).toBe(options()[1]);

    options()[1].click();
    expect(navigate).toHaveBeenCalledWith([], {
      relativeTo: TestBed.inject(ActivatedRoute),
      queryParams: {
        customer_type: 'COMPANY',
        page: null,
        category_id: null,
        subcategory_id: null,
      },
      queryParamsHandling: 'merge',
    });
    queryParams.next(convertToParamMap({ customer_type: 'COMPANY' }));
    tick();
    fixture.detectChanges();
    expect(options()[0].getAttribute('aria-pressed')).toBe('false');
    expect(options()[1].getAttribute('aria-pressed')).toBe('true');
    expect(getComputedStyle(options()[1]).backgroundColor).toBe('rgb(49, 92, 69)');
    expect(api.list.calls.mostRecent().args[0].customerType).toBe('COMPANY');
    expect(api.taxonomy.calls.mostRecent().args[0]).toBe('COMPANY');

    navigate.calls.reset();
    options()[0].click();
    expect(navigate).toHaveBeenCalledWith([], {
      relativeTo: TestBed.inject(ActivatedRoute),
      queryParams: {
        customer_type: 'INDIVIDUAL',
        page: null,
        category_id: null,
        subcategory_id: null,
      },
      queryParamsHandling: 'merge',
    });
    queryParams.next(convertToParamMap({ customer_type: 'INDIVIDUAL' }));
    tick();
    fixture.detectChanges();
    expect(options()[0].getAttribute('aria-pressed')).toBe('true');
    expect(options()[1].getAttribute('aria-pressed')).toBe('false');
    expect(api.list.calls.mostRecent().args[0].customerType).toBe('INDIVIDUAL');
  }));

  it('restores the Company audience from the customer_type query parameter on refresh', () => {
    const companyParams = convertToParamMap({ customer_type: 'COMPANY' });
    route.snapshot.queryParamMap = companyParams;
    queryParams.next(companyParams);
    const fixture = TestBed.createComponent(AdminProductsPage);
    fixture.detectChanges();

    const options = [...fixture.nativeElement.querySelectorAll('.audience-option')] as HTMLButtonElement[];
    expect(options[0].getAttribute('aria-pressed')).toBe('false');
    expect(options[1].getAttribute('aria-pressed')).toBe('true');
    expect(api.list.calls.mostRecent().args[0].customerType).toBe('COMPANY');
    expect(api.taxonomy.calls.mostRecent().args[0]).toBe('COMPANY');
  });

  it('renders exact states, null and zero stock, inactive taxonomy and pagination', () => {
    const fixture = TestBed.createComponent(AdminProductsPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    expect(text).toContain('41 résultats');
    expect(text).toContain('Non renseigné');
    expect(text).toMatch(/0\s+pièce/);
    expect(text).toContain('Catégorie inactive');
    expect(text).toContain('Sous-catégorie inactive');
    expect(text).toContain('Promotion active');
    expect(text).toContain('Inactif');
    expect(fixture.nativeElement.querySelector('table th').textContent).toContain('Produit');
    expect(fixture.componentInstance.hasNext()).toBeTrue();
    expect(fixture.nativeElement.querySelector('.page-header h1')?.textContent).toContain('Produits');
    expect(fixture.nativeElement.querySelector('.header-actions a')?.getAttribute('href')).toContain('/admin/products/new');
    expect([...fixture.nativeElement.querySelectorAll('.desktop th[scope="col"]')].map((heading: Element) => heading.textContent?.trim())).toEqual([
      'Produit', 'Classification', 'Prix', 'Stock', 'Promotion', 'État', 'Actions',
    ]);
    const row = fixture.nativeElement.querySelector('.desktop tbody tr') as HTMLElement;
    expect(row.querySelector('.product-name')?.textContent).toContain('REF');
    expect(row.querySelector('.classification')?.textContent).toContain('Inactive Sub');
    expect(row.querySelector('.price')?.textContent).toContain('TVA 8.10 % · pièce');
    expect(row.querySelector('.stock')?.textContent).toContain('Seuil : 1 pièce');
    const mobile = fixture.nativeElement.querySelector('.mobile article') as HTMLElement;
    expect(mobile.textContent).toContain('TVA');
    expect(mobile.textContent).toContain('Unité');
    expect(mobile.textContent).toContain('Seuil');
    expect(mobile.textContent).toContain('Promotion active');
  });

  it('renders empty and retryable error states', () => {
    api.list.and.returnValue(throwError(() => new Error('private')));
    const fixture = TestBed.createComponent(AdminProductsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain('Impossible de charger les produits.');
    api.list.and.returnValue(of({ items: [], page: 1, limit: 40, total: 0n }));
    fixture.componentInstance.load();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucun produit.');
  });

  it('offers both actions and cancels while restoring the trigger focus', async () => {
    const fixture = TestBed.createComponent(AdminProductsPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    const buttons = stateButtons(fixture.nativeElement);
    expect(buttons.map((button) => button.textContent?.trim())).toEqual(['Désactiver', 'Réactiver']);

    buttons[0].focus();
    buttons[0].click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]').textContent).toContain('Il ne sera plus disponible dans le Catalogue.');

    fixture.componentInstance.cancelState();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(buttons[0]);
    expect(api.deactivateProduct).not.toHaveBeenCalled();
  });

  it('contextualizes state actions and closes the dialog with Escape', async () => {
    const fixture = TestBed.createComponent(AdminProductsPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    const button = stateButtons(fixture.nativeElement)[0];
    expect(button.getAttribute('aria-label')).toBe('Désactiver Produit');

    button.focus();
    button.click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    await fixture.whenStable();

    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(button);
  });

  it('prevents double submit, reloads and focuses the fallback after deactivation', async () => {
    const response = new Subject<{ id: string; active: boolean; updated_at: string }>();
    api.deactivateProduct.and.returnValue(response);
    const fixture = TestBed.createComponent(AdminProductsPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    stateButtons(fixture.nativeElement)[0].click();
    fixture.detectChanges();

    fixture.componentInstance.confirmState();
    fixture.componentInstance.confirmState();
    expect(api.deactivateProduct).toHaveBeenCalledOnceWith('1', '2026-01-01T00:00:00Z', 'INDIVIDUAL');
    expect(fixture.componentInstance.mutating()).toBeTrue();

    response.next({ id: '1', active: false, updated_at: '2026-01-02T00:00:00Z' });
    response.complete();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Publication désactivée.');
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('h1'));
  });

  it('reactivates an inactive product with its exact optimistic version', () => {
    api.activateProduct.and.returnValue(of({ id: '2', active: true, updated_at: '2026-01-02T00:00:00Z' }));
    const fixture = TestBed.createComponent(AdminProductsPage);
    fixture.detectChanges();
    stateButtons(fixture.nativeElement)[1].click();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]').textContent).toContain('Réactiver ce produit ?');
    fixture.componentInstance.confirmState();
    fixture.detectChanges();
    expect(api.activateProduct).toHaveBeenCalledOnceWith('2', '2026-01-01T00:00:00Z', 'INDIVIDUAL');
    expect(fixture.nativeElement.textContent).toContain('Publication réactivée.');
  });

  it('reports a stale product and reloads without a false success', () => {
    api.deactivateProduct.and.returnValue(throwError(() => ({ error: { error: { code: 'stale_product' } } })));
    const fixture = TestBed.createComponent(AdminProductsPage);
    fixture.detectChanges();
    stateButtons(fixture.nativeElement)[0].click();
    fixture.detectChanges();
    fixture.componentInstance.confirmState();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain('Ce produit a été modifié entre-temps.');
    expect(fixture.nativeElement.textContent).not.toContain('Publication désactivée.');
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('keeps the dialog open and exposes a controlled server error', () => {
    api.deactivateProduct.and.returnValue(throwError(() => ({ status: 500 })));
    const fixture = TestBed.createComponent(AdminProductsPage);
    fixture.detectChanges();
    stateButtons(fixture.nativeElement)[0].click();
    fixture.detectChanges();
    fixture.componentInstance.confirmState();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain('Impossible de modifier l’état de la publication. Réessayez.');
    expect(fixture.nativeElement.textContent).not.toContain('Publication désactivée.');
  });
});

function stateButtons(root: HTMLElement): HTMLButtonElement[] {
  return Array.from(
    root.querySelectorAll<HTMLButtonElement>('.desktop tbody button, .mobile article button'),
  ).filter((button) => button.getClientRects().length > 0);
}

function product(stockQuantity: string | null) {
  return { id: stockQuantity === null ? '1' : '2', reference: 'REF', name: 'Produit', detail: null, categoryId: '1', categoryName: 'Inactive Cat', categoryActive: false, subcategoryId: '2', subcategoryName: 'Inactive Sub', subcategoryActive: false, priceCents: 810, taxCategoryId: '3', taxRate: '8.10', unit: 'PIECE', origin: null, stockQuantity, minimumStock: '1.000', critical: false, active: stockQuantity === null, imageAvailable: false, promotionExists: true, promotionStatus: 'EFFECTIVE' as const, updatedAt:'2026-01-01T00:00:00Z' };
}
