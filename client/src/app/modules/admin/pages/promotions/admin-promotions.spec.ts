import { HttpErrorResponse } from '@angular/common/http';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminPromotionsApiService } from '../../data-access/admin-promotions-api.service';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminPromotion } from '../../data-access/admin-promotions-api.models';
import { AdminPromotionsPage } from './admin-promotions';
describe('AdminPromotionsPage', () => {
  it('renders list, states and actions', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', [
      'list',
      'create',
      'update',
      'disable',
    ]);
    api.list.and.returnValue(
      of({
        items: [promotionRow()],
        page: 1,
        limit: 40,
        total: 1n,
      }),
    );
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api }, { provide: AdminProductsApiService, useValue: jasmine.createSpyObj('AdminProductsApiService', ['search']) }],
    }).compileComponents();
    const f = TestBed.createComponent(AdminPromotionsPage);
    f.detectChanges();
    const text = f.nativeElement.textContent;
    expect(text).toContain('Promotions');
    expect(text).toContain('Produit');
    expect(text).toContain('Effective');
    expect(text).toContain('Modifier');
    expect(text).toContain('Désactiver');
    expect(text).toContain('Nouvelle promotion');
  });

  it('matches the compact accessible audience selector used by Taxonomy and Products', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', [
      'list',
      'create',
      'update',
      'disable',
    ]);
    api.list.and.returnValue(of({ items: [], page: 1, limit: 40, total: 0n }));
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [
        provideRouter([]),
        { provide: AdminPromotionsApiService, useValue: api },
        {
          provide: AdminProductsApiService,
          useValue: jasmine.createSpyObj('AdminProductsApiService', ['search']),
        },
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(AdminPromotionsPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();

    const group = fixture.nativeElement.querySelector('.audience-switcher') as HTMLElement;
    const options = [...group.querySelectorAll('button')] as HTMLButtonElement[];
    expect(group.getAttribute('role')).toBe('group');
    expect(group.getAttribute('aria-labelledby')).toBe('promotions-audience-label');
    expect(options.map((option) => option.textContent?.trim())).toEqual([
      'Particuliers',
      'Entreprises',
    ]);
    expect(options[0].getAttribute('aria-pressed')).toBe('true');
    expect(options[1].getAttribute('aria-pressed')).toBe('false');

    const active = getComputedStyle(options[0]);
    const inactive = getComputedStyle(options[1]);
    expect(active.backgroundColor).toBe('rgb(49, 92, 69)');
    expect(active.color).toBe('rgb(255, 255, 255)');
    expect(inactive.backgroundColor).toBe('rgb(248, 250, 247)');
    expect(inactive.color).toBe('rgb(25, 52, 40)');
    expect(active.borderRadius).toBe(inactive.borderRadius);
    expect(active.minHeight).toBe(inactive.minHeight);
    expect(active.paddingLeft).toBe(inactive.paddingLeft);
    expect(active.paddingRight).toBe(inactive.paddingRight);

    options[1].focus();
    expect(document.activeElement).toBe(options[1]);
    fixture.componentInstance.audience.set('COMPANY');
    fixture.detectChanges();
    expect(options[0].getAttribute('aria-pressed')).toBe('false');
    expect(options[1].getAttribute('aria-pressed')).toBe('true');
    fixture.nativeElement.remove();
  });

  it('aligns a multiline promotion row uniformly without fixing its height', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', [
      'list',
      'create',
      'update',
      'disable',
    ]);
    api.list.and.returnValue(
      of({
        items: [
          {
            ...promotionRow(),
            productName: 'CHTAURA BABAGHANNOUJ AUBERGINE ET PÂTE DE SÉSAME 370G',
            reference: 'P123079',
            subcategoryName: 'Conserves végétales',
            promotion: {
              ...promotion(),
              startsAt: new Date('2026-09-14T14:04:00Z'),
              endsAt: new Date('2026-09-21T14:04:00Z'),
            },
          },
        ],
        page: 1,
        limit: 40,
        total: 1n,
      }),
    );
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [
        provideRouter([]),
        { provide: AdminPromotionsApiService, useValue: api },
        {
          provide: AdminProductsApiService,
          useValue: jasmine.createSpyObj('AdminProductsApiService', ['search']),
        },
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(AdminPromotionsPage);
    fixture.detectChanges();

    const headers = [...fixture.nativeElement.querySelectorAll('thead th')] as HTMLElement[];
    const row = fixture.nativeElement.querySelector('tbody tr') as HTMLTableRowElement;
    const cells = [...row.querySelectorAll('td')] as HTMLTableCellElement[];
    expect(headers.map((header) => header.textContent?.trim())).toEqual([
      'Produit',
      'Prix normal HT',
      'Catégorie',
      'Sous-catégorie',
      'Prix promo HT',
      'État',
      'Début',
      'Fin',
      'Actions',
    ]);
    expect(cells.length).toBe(headers.length);
    const lineHeight = getComputedStyle(headers[0]).lineHeight;
    expect(lineHeight).not.toBe('normal');
    for (const cell of [...headers, ...cells]) {
      expect(getComputedStyle(cell).verticalAlign).toBe('middle');
      expect(getComputedStyle(cell).lineHeight).toBe(lineHeight);
    }
    expect(getComputedStyle(cells[0]).display).toBe('table-cell');
    expect(cells[0].querySelector('.product-cell')?.textContent).toContain('P123079');
    expect(cells[3].textContent).toContain('Conserves végétales');
    expect(cells[6].querySelectorAll('.date-cell span').length).toBe(2);
    expect(cells[7].querySelectorAll('.date-cell span').length).toBe(2);
    expect(
      [...cells[8].querySelectorAll('button')].map((button) => button.textContent?.trim()),
    ).toEqual(['Modifier', 'Désactiver']);
    expect(row.style.height).toBe('');
  });

  it('shows a published product without promotion and preselects it for creation', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', ['list', 'create', 'update', 'disable']);
    api.list.and.returnValue(of({
      items: [{ productId: '3', reference: 'P000003', productName: 'Sans promo', categoryName: 'Épicerie', subcategoryName: 'Standard', normalPriceCents: 600, promotion: null }],
      page: 1, limit: 40, total: 1n,
    }));
    const productsApi = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', ['search']);
    productsApi.search.and.returnValue(of([]));
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api }, { provide: AdminProductsApiService, useValue: productsApi }],
    }).compileComponents();
    const fixture = TestBed.createComponent(AdminPromotionsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Sans promo');
    expect(fixture.nativeElement.textContent).toContain('Épicerie');
    expect(fixture.nativeElement.textContent).toContain('Créer une promotion');
    visibleButton(fixture.nativeElement, 'Créer une promotion').click();
    fixture.detectChanges();
    expect(fixture.componentInstance.form.controls.productId.value).toBe('3');
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
  });
});

describe('AdminPromotionsPage focus', () => {
  let api: jasmine.SpyObj<AdminPromotionsApiService>;
  afterEach(() => document.querySelectorAll('app-admin-promotions').forEach((element) => element.remove()));
  beforeEach(async () => {
    api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', [
      'list',
      'create',
      'update',
      'disable',
    ]);
    api.list.and.returnValue(of({ items: [promotionRow()], page: 1, limit: 40, total: 1n }));
    const productsApi = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', ['search']);
    productsApi.search.and.returnValue(of([]));
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api }, { provide: AdminProductsApiService, useValue: productsApi }],
    }).compileComponents();
  });
  it('focuses create, traps focus, and restores the trigger on cancel', fakeAsync(() => {
    const f = TestBed.createComponent(AdminPromotionsPage);
    document.body.appendChild(f.nativeElement);
    f.detectChanges();
    const trigger = [...f.nativeElement.querySelectorAll('button')].find((x: HTMLButtonElement) =>
      x.textContent?.includes('Nouvelle'),
    ) as HTMLButtonElement;
    trigger.focus();
    trigger.click();
    f.detectChanges();
    tick();
    const search = f.nativeElement.querySelector('input[cdkfocusinitial]') as HTMLInputElement;
    expect(document.activeElement).toBe(search);
    const anchors = f.nativeElement.querySelectorAll(
      '.cdk-focus-trap-anchor',
    ) as NodeListOf<HTMLElement>;
    anchors[1].focus();
    anchors[1].dispatchEvent(new FocusEvent('focus'));
    tick();
    expect(document.activeElement).toBe(search);
    anchors[0].focus();
    anchors[0].dispatchEvent(new FocusEvent('focus'));
    tick();
    expect((document.activeElement as HTMLElement).textContent).toContain('Annuler');
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    f.detectChanges();
    tick();
    expect(f.nativeElement.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
    trigger.click();
    f.detectChanges();
    tick();
    const cancel = [...f.nativeElement.querySelectorAll('[role="dialog"] button')].find(
      (button: HTMLButtonElement) => button.textContent?.includes('Annuler'),
    ) as HTMLButtonElement;
    cancel.click();
    f.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);
  }));
  it('focuses price for update and restores its trigger after success', fakeAsync(() => {
    const pending = new Subject<AdminPromotion>();
    api.update.and.returnValue(pending);
    const f = TestBed.createComponent(AdminPromotionsPage);
    document.body.appendChild(f.nativeElement);
    f.detectChanges();
    const trigger = visibleButton(f.nativeElement, 'Modifier');
    trigger.click();
    f.detectChanges();
    tick();
    const price = f.nativeElement.querySelector(
      'input[formcontrolname="price"]',
    ) as HTMLInputElement;
    expect(document.activeElement).toBe(price);
    f.componentInstance.save();
    price.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    f.detectChanges();
    expect(f.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    pending.next(promotion());
    pending.complete();
    f.detectChanges();
    tick();
    expect(document.activeElement).toBe(trigger);
  }));
  it('keeps an exploitable trapped focus after a server error', fakeAsync(() => {
    api.update.and.returnValue(throwError(() => new HttpErrorResponse({ status: 422 })));
    const f = TestBed.createComponent(AdminPromotionsPage);
    document.body.appendChild(f.nativeElement);
    f.detectChanges();
    const trigger = visibleButton(f.nativeElement, 'Modifier');
    trigger.click();
    f.detectChanges();
    tick();
    f.componentInstance.save();
    f.detectChanges();
    const dialog = f.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.contains(document.activeElement)).toBeTrue();
    expect(f.nativeElement.textContent).toContain('Prix ou période');
  }));
});

function promotion(): AdminPromotion {
  return {
    id: '1',
    productId: '2',
    reference: 'REF',
    productName: 'Produit',
    normalPriceCents: 500,
    promotionalPriceCents: 400,
    active: true,
    startsAt: null,
    endsAt: null,
    status: 'EFFECTIVE',
    effective: true,
    createdAt: new Date(),
    updatedAt: new Date(),
  };
}

function promotionRow() {
  return {
    productId: '2',
    reference: 'REF',
    productName: 'Produit',
    categoryName: 'Épicerie',
    subcategoryName: 'Standard',
    normalPriceCents: 500,
    promotion: promotion(),
  };
}

function visibleButton(root: HTMLElement, label: string): HTMLButtonElement {
  return Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
    (button) => button.textContent?.trim() === label && button.getClientRects().length > 0,
  ) as HTMLButtonElement;
}
