import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminProductsPage } from './admin-products';

describe('AdminProductsPage', () => {
  let api: jasmine.SpyObj<AdminProductsApiService>;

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
    await TestBed.configureTestingModule({ imports: [AdminProductsPage], providers: [provideRouter([]), { provide: AdminProductsApiService, useValue: api }] }).compileComponents();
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
    expect(fixture.nativeElement.querySelector('table th').textContent).toContain('Référence');
    expect(fixture.componentInstance.hasNext()).toBeTrue();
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
