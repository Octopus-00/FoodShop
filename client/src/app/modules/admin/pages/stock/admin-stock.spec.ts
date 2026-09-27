import { HttpErrorResponse } from '@angular/common/http';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { ActivatedRoute, convertToParamMap } from '@angular/router';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';

import { AdminStockApiService } from '../../data-access/admin-stock-api.service';
import { AdminStockPage } from '../../data-access/admin-stock-api.models';
import { AdminStockPageComponent } from './admin-stock';

// The route stream and delayed API responses distinguish debounce behavior, stale refreshes and expected-quantity conflicts.
describe('AdminStockPageComponent', () => {
  let api: jasmine.SpyObj<AdminStockApiService>;
  let params: BehaviorSubject<ReturnType<typeof convertToParamMap>>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminStockApiService>('AdminStockApiService', [
      'list',
      'adjustStock',
    ]);
    params = new BehaviorSubject(convertToParamMap({}));
    await TestBed.configureTestingModule({
      imports: [AdminStockPageComponent],
      providers: [
        provideRouter([]),
        { provide: AdminStockApiService, useValue: api },
        { provide: ActivatedRoute, useValue: { queryParamMap: params, snapshot: {} } },
      ],
    }).compileComponents();
  });

  it('shows loading then exact normal, zero-critical, and missing stock states', () => {
    const pending = new Subject<AdminStockPage>();
    api.list.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Chargement du stock');

    pending.next(page());
    pending.complete();
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const value of [
      'REF-NORMAL',
      '12.5 kg',
      'Normal',
      'REF-ZERO',
      '0 pièce',
      'Critique',
      'REF-ABSENT',
      'Non renseigné',
      'Stock non renseigné',
    ]) {
      expect(text).toContain(value);
    }
    expect(fixture.nativeElement.querySelector('input[type="number"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/stock/movements"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('.result-count')?.textContent).toContain('3 produits actifs');
    expect(
      [...fixture.nativeElement.querySelectorAll('thead th')].map((cell: HTMLElement) =>
        cell.textContent?.trim(),
      ),
    ).toEqual([
      'Référence',
      'Produit',
      'Unité',
      'Stock actuel',
      'Seuil critique',
      'État',
      'Action',
    ]);
    expect(
      [...fixture.nativeElement.querySelectorAll('tbody tr:first-child td')].map(
        (cell: HTMLElement) => cell.dataset['label'],
      ),
    ).toEqual([
      'Référence',
      'Produit',
      'Unité',
      'Stock actuel',
      'Seuil critique',
      'État',
      'Action',
    ]);
    expect(fixture.nativeElement.querySelectorAll('.status-badge.is-critical').length).toBe(2);
  });

  it('synchronizes critical and debounced search filters through query parameters', fakeAsync(() => {
    api.list.and.returnValue(of(page()));
    const router = TestBed.inject(Router);
    const navigate = spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();

    fixture.componentInstance.selectCritical(true);
    expect(navigate).toHaveBeenCalledWith(
      [],
      jasmine.objectContaining({ queryParams: { page: null, critical: 'true', q: null } }),
    );
    navigate.calls.reset();
    fixture.componentInstance.search.setValue('huile_100%');
    tick(249);
    expect(navigate).not.toHaveBeenCalled();
    tick(1);
    expect(navigate).toHaveBeenCalledWith(
      [],
      jasmine.objectContaining({ queryParams: { page: null, critical: null, q: 'huile_100%' } }),
    );
  }));

  it('uses exact decimal total pagination and loads URL filters', () => {
    params.next(convertToParamMap({ page: '2', critical: 'true', q: 'farine' }));
    api.list.and.returnValue(of({ ...page(), page: 2, limit: 40, total: '9007199254740993' }));
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    expect(api.list).toHaveBeenCalledOnceWith({
      page: 2,
      limit: 40,
      search: 'farine',
      criticalOnly: true,
    });
    expect(fixture.componentInstance.hasNext()).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('9007199254740993 produits critiques');
  });

  it('shows a controlled error and retries', () => {
    api.list.and.returnValues(
      throwError(() => new Error('SENSITIVE')),
      of(page()),
    );
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger le stock.');
    expect(fixture.nativeElement.textContent).not.toContain('SENSITIVE');
    fixture.componentInstance.retry();
    fixture.detectChanges();
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('REF-NORMAL');
  });

  it('shows the critical empty state from an empty API array', () => {
    params.next(convertToParamMap({ critical: 'true' }));
    api.list.and.returnValue(of({ items: [], page: 1, limit: 40, total: '0' }));
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucun produit en stock critique.');
  });

  it('opens the accessible dialog, validates decimals, and prevents a double submit', () => {
    api.list.and.returnValue(of(page()));
    const pending = new Subject<{
      productId: string;
      quantity: string;
      minimumStock: string;
      critical: boolean;
    }>();
    api.adjustStock.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    fixture.componentInstance.openAdjustment(page().items[0]);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(fixture.nativeElement.textContent).toContain('12.5 kg');
    expect(fixture.nativeElement.textContent).toContain('Nouveau stock total');
    expect(fixture.nativeElement.textContent).toContain('Motif du mouvement');
    expect(fixture.nativeElement.querySelector('[role="dialog"]')?.getAttribute('aria-describedby'))
      .toBe('adjust-description');
    expect(fixture.componentInstance.adjustment.value).toBe('12.5');
    const options = [...fixture.nativeElement.querySelectorAll('#adjust-movement-type option')].map(
      (option: HTMLOptionElement) => option.textContent?.trim(),
    );
    expect(options).toEqual(['Sélectionner', 'Réception', 'Ajustement', 'Perte', 'Retour']);
    expect(options).not.toContain('Vente');
    fixture.componentInstance.adjustment.setValue('2.500');
    fixture.componentInstance.movementType.setValue('LOSS');
    expect(fixture.componentInstance.validAdjustment()).toBeTrue();
    fixture.componentInstance.submitAdjustment();
    fixture.componentInstance.submitAdjustment();
    expect(api.adjustStock).toHaveBeenCalledOnceWith('1', '2.500', '12.500', 'LOSS');
    pending.next({ productId: '1', quantity: '2.500', minimumStock: '2.000', critical: false });
    pending.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Stock mis à jour.');
  });

  it('sends the exact real zero-stock receipt payload and compacts quantities for display', () => {
    api.list.and.returnValue(of(page()));
    api.adjustStock.and.returnValue(
      of({ productId: '2', quantity: '1000.000', minimumStock: '0.000', critical: false }),
    );
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();

    fixture.componentInstance.openAdjustment(page().items[1]);
    expect(fixture.componentInstance.adjustment.value).toBe('0');
    fixture.componentInstance.adjustment.setValue('1000.000');
    fixture.componentInstance.movementType.setValue('RECEIPT');
    fixture.componentInstance.submitAdjustment();

    expect(api.adjustStock).toHaveBeenCalledOnceWith('2', '1000.000', '0.000', 'RECEIPT');
    for (const [canonical, compact] of [
      ['0.000', '0'],
      ['10.000', '10'],
      ['2.500', '2.5'],
      ['2.050', '2.05'],
      ['2.125', '2.125'],
    ]) {
      expect(fixture.componentInstance.displayQuantity(canonical)).toBe(compact);
    }
  });

  it('supports missing stock and reloads after an optimistic conflict', () => {
    api.list.and.returnValue(of(page()));
    api.adjustStock.and.returnValue(throwError(() => new HttpErrorResponse({ status: 409 })));
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    fixture.componentInstance.openAdjustment(page().items[2]);
    fixture.componentInstance.adjustment.setValue('2');
    fixture.componentInstance.movementType.setValue('RECEIPT');
    fixture.componentInstance.submitAdjustment();
    fixture.detectChanges();
    expect(api.adjustStock).toHaveBeenCalledOnceWith('3', '2', null, 'RECEIPT');
    expect(fixture.nativeElement.textContent).toContain('Le stock a été modifié entre-temps.');
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('traps focus and restores it after Escape or a successful adjustment', fakeAsync(() => {
    api.list.and.returnValue(of(page()));
    const pending = new Subject<{
      productId: string;
      quantity: string;
      minimumStock: string;
      critical: boolean;
    }>();
    api.adjustStock.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('tbody button') as HTMLButtonElement;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    tick();
    const quantity = fixture.nativeElement.querySelector('#adjust-quantity') as HTMLInputElement;
    expect(document.activeElement).toBe(quantity);
    const anchors = fixture.nativeElement.querySelectorAll(
      '.cdk-focus-trap-anchor',
    ) as NodeListOf<HTMLElement>;
    anchors[1].focus();
    anchors[1].dispatchEvent(new FocusEvent('focus'));
    tick();
    expect(document.activeElement).toBe(quantity);
    anchors[0].focus();
    anchors[0].dispatchEvent(new FocusEvent('focus'));
    tick();
    expect((document.activeElement as HTMLElement).textContent).toContain("Confirmer l'ajustement");
    quantity.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    tick();
    fixture.componentInstance.adjustment.setValue('2.500');
    fixture.componentInstance.movementType.setValue('LOSS');
    fixture.componentInstance.submitAdjustment();
    quantity.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    pending.next({ productId: '1', quantity: '2.500', minimumStock: '2.000', critical: false });
    pending.complete();
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);

    trigger.click();
    fixture.detectChanges();
    tick();
    const cancel = [...fixture.nativeElement.querySelectorAll('[role="dialog"] button')].find(
      (button: HTMLButtonElement) => button.textContent?.includes('Annuler'),
    ) as HTMLButtonElement;
    cancel.click();
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);
  }));

  it('keeps backdrop clicks inside the dialog focus flow without closing it', fakeAsync(() => {
    api.list.and.returnValue(of(page()));
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('tbody button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    tick();
    const quantity = fixture.nativeElement.querySelector('#adjust-quantity') as HTMLInputElement;
    const backdrop = fixture.nativeElement.querySelector('.dialog-backdrop') as HTMLElement;
    expect(document.activeElement).toBe(quantity);

    quantity.blur();
    backdrop.click();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(document.activeElement).toBe(quantity);

    const focus = spyOn(quantity, 'focus').and.callThrough();
    (fixture.nativeElement.querySelector('.dialog-product') as HTMLElement).click();
    expect(focus).not.toHaveBeenCalled();

    quantity.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    tick();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  }));

  it('keeps focus in the stock dialog after a server error and uses a fallback when needed', fakeAsync(() => {
    api.list.and.returnValue(of(page()));
    api.adjustStock.and.returnValue(throwError(() => new HttpErrorResponse({ status: 500 })));
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('tbody button') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();
    tick();
    fixture.componentInstance.adjustment.setValue('2.500');
    fixture.componentInstance.movementType.setValue('LOSS');
    fixture.componentInstance.submitAdjustment();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(
      (fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement).contains(
        document.activeElement,
      ),
    ).toBeTrue();
    trigger.remove();
    fixture.componentInstance.closeAdjustment();
    fixture.detectChanges();
    tick();
    expect(document.activeElement).toBe(fixture.nativeElement.querySelector('#stock-page-title'));
  }));

  it('requires a controlled motif and validates its direction without an HTTP call', () => {
    api.list.and.returnValue(of(page()));
    const fixture = TestBed.createComponent(AdminStockPageComponent);
    fixture.detectChanges();
    fixture.componentInstance.openAdjustment(page().items[0]);
    fixture.componentInstance.adjustment.setValue('20');
    fixture.componentInstance.submitAdjustment();
    fixture.detectChanges();
    expect(api.adjustStock).not.toHaveBeenCalled();
    expect(fixture.nativeElement.textContent).toContain('Sélectionnez un motif.');

    fixture.componentInstance.movementType.setValue('LOSS');
    fixture.componentInstance.submitAdjustment();
    fixture.detectChanges();
    expect(api.adjustStock).not.toHaveBeenCalled();
    expect(fixture.nativeElement.textContent).toContain('Une perte doit diminuer le stock.');

    fixture.componentInstance.movementType.setValue('RECEIPT');
    expect(fixture.componentInstance.validAdjustment()).toBeTrue();

    fixture.componentInstance.movementType.setValue('ADJUSTMENT');
    for (const quantity of ['-1', '1.2345', '1000000000']) {
      fixture.componentInstance.adjustment.setValue(quantity);
      expect(fixture.componentInstance.validAdjustment()).toBeFalse();
      expect(fixture.componentInstance.validationMessage()).toContain('quantité valide');
    }
    fixture.componentInstance.adjustment.setValue('999999999.999');
    expect(fixture.componentInstance.validAdjustment()).toBeTrue();
    expect(api.adjustStock).not.toHaveBeenCalled();
  });
});

function page(): AdminStockPage {
  return {
    page: 1,
    limit: 40,
    total: '3',
    items: [
      {
        productId: '1',
        reference: 'REF-NORMAL',
        name: 'Normal',
        unit: 'KG',
        quantity: '12.500',
        minimumStock: '2.000',
        critical: false,
      },
      {
        productId: '2',
        reference: 'REF-ZERO',
        name: 'Zéro',
        unit: 'PIECE',
        quantity: '0.000',
        minimumStock: '0.000',
        critical: true,
      },
      {
        productId: '3',
        reference: 'REF-ABSENT',
        name: 'Absent',
        unit: 'L',
        quantity: null,
        minimumStock: '1.000',
        critical: true,
      },
    ],
  };
}
