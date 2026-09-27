import { HttpErrorResponse } from '@angular/common/http';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminPromotionsApiService } from '../../data-access/admin-promotions-api.service';
import { AdminProductsApiService } from '../../data-access/admin-products-api.service';
import { AdminPromotion } from '../../data-access/admin-promotions-api.models';
import { AdminProductDetail } from '../../data-access/admin-products-api.models';
import { AdminPromotionsPage } from './admin-promotions';
// Product search and promotion API doubles exercise debounced lookup, form transformations and mutation lifecycle as one workflow.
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
      'Classification',
      'Prix HT',
      'Promotion',
      'État et période',
      'Actions',
    ]);
    expect(cells.length).toBe(headers.length);
    expect(getComputedStyle(cells[0]).display).toBe('table-cell');
    expect(cells[0].textContent).toContain('P123079');
    expect(cells[1].textContent).toContain('Conserves végétales');
    expect(cells[2].textContent).toContain('5.00');
    expect(cells[2].textContent).toContain('4.00');
    expect(cells[4].querySelectorAll('.period-row').length).toBe(2);
    expect(
      [...cells[5].querySelectorAll('button')].map((button) => button.textContent?.trim()),
    ).toEqual(['Modifier', 'Désactiver']);
    expect(row.style.height).toBe('');
  });

  it('keeps start and end on separate aligned rows in the table and cards, including missing dates', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', ['list', 'create', 'update', 'disable']);
    const start = new Date('2026-09-14T14:15:00Z');
    const end = new Date('2026-09-21T14:15:00Z');
    const cases = [
      { ...promotionRow(), productId: 'both', promotion: promotion({ startsAt: start, endsAt: end }) },
      { ...promotionRow(), productId: 'start', promotion: promotion({ startsAt: start }) },
      { ...promotionRow(), productId: 'end', promotion: promotion({ endsAt: end }) },
      { ...promotionRow(), productId: 'none', promotion: promotion() },
      { ...promotionRow(), productId: 'no-promotion', promotion: null },
    ];
    api.list.and.returnValue(of({ items: cases, page: 1, limit: 40, total: 5n }));
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api },
        { provide: AdminProductsApiService, useValue: jasmine.createSpyObj('AdminProductsApiService', ['search']) }],
    }).compileComponents();
    const fixture = TestBed.createComponent(AdminPromotionsPage);
    fixture.detectChanges();

    for (const selector of ['tbody tr', '.mobile article']) {
      const rows = [...fixture.nativeElement.querySelectorAll(selector)] as HTMLElement[];
      expect(rows.length).toBe(5);
      rows.forEach((row, index) => {
        const periodRows = [...row.querySelectorAll('.period-row')] as HTMLElement[];
        expect(periodRows.length).toBe(2);
        expect(periodRows.map((periodRow) => periodRow.querySelector('span')?.textContent?.trim()))
          .toEqual(['Début :', 'Fin :']);
        expect(getComputedStyle(periodRows[0]).display).toBe('grid');
        const values = periodRows.map((periodRow) => periodRow.querySelector('span:last-child')?.textContent?.trim());
        expect(values[0] === '—').toBe(index === 2 || index >= 3);
        expect(values[1] === '—').toBe(index === 1 || index >= 3);
      });
      expect(rows[4].textContent).toContain('Sans promotion');
    }
  });

  it('shows the filtered product total, final price and complete mobile card', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', ['list', 'create', 'update', 'disable']);
    api.list.and.returnValue(of({ items: [promotionRow()], page: 1, limit: 40, total: 1n }));
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api },
        { provide: AdminProductsApiService, useValue: jasmine.createSpyObj('AdminProductsApiService', ['search']) }],
    }).compileComponents();
    const fixture = TestBed.createComponent(AdminPromotionsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.result-count').textContent.trim()).toBe('1 produit');
    const price = fixture.nativeElement.querySelector('tbody .price-cell') as HTMLElement;
    expect(price.textContent).toContain('Normal');
    expect(price.textContent).toContain('5.00');
    expect(price.textContent).toContain('Final promo');
    expect(price.textContent).toContain('4.00');
    const badge = fixture.nativeElement.querySelector('tbody .status-badge') as HTMLElement;
    expect(badge.textContent?.trim()).toBe('Effective');
    expect(badge.getAttribute('data-status')).toBe('EFFECTIVE');
    const card = fixture.nativeElement.querySelector('.mobile article') as HTMLElement;
    for (const value of ['Produit', 'REF', '5.00', '4.00', 'Promotion standard', 'Épicerie', 'Standard', 'Effective', 'Début', 'Fin', 'Modifier', 'Désactiver']) {
      expect(card.textContent).withContext(value).toContain(value);
    }
  });

  it('keeps the quantity threshold visible in the table and mobile card', async () => {
    const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', ['list', 'create', 'update', 'disable']);
    api.list.and.returnValue(of({
      items: [{ ...promotionRow(), promotion: promotion({ minimumQuantity: 3 }) }],
      page: 1, limit: 40, total: 1n,
    }));
    await TestBed.configureTestingModule({
      imports: [AdminPromotionsPage],
      providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api },
        { provide: AdminProductsApiService, useValue: jasmine.createSpyObj('AdminProductsApiService', ['search']) }],
    }).compileComponents();
    const fixture = TestBed.createComponent(AdminPromotionsPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('tbody .kind-cell').textContent).toContain('Dès 3');
    expect(fixture.nativeElement.querySelector('.mobile .card-kind').textContent).toContain('Dès 3');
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

describe('AdminPromotionsPage quantity threshold', () => {
  it('groups Create into product, promotion and optional period with the selected product price', async () => {
    const { fixture } = await quantityFixture('KG');
    fixture.componentInstance.openCreate(undefined, promotionRow());
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.getAttribute('aria-labelledby')).toBe('promotion-dialog-title');
    expect(dialog.querySelector('h2')?.textContent).toContain('Nouvelle promotion');
    expect(dialog.querySelector('.dialog-header')?.textContent).toContain('Particuliers');
    expect([...dialog.querySelectorAll('.dialog-section h3')].map((heading) => heading.textContent?.trim()))
      .toEqual(['Produit', 'Promotion', 'Période']);
    expect(dialog.querySelector('.product-context')?.textContent).toContain('Produit');
    expect(dialog.querySelector('.product-context')?.textContent).toContain('REF');
    expect(dialog.querySelector('.product-context')?.textContent).toContain('5.00');
    expect(dialog.textContent).toContain('Prix promotionnel final HT');
    expect(dialog.textContent).toContain('Dates facultatives.');
    const period = dialog.querySelector('.period-section') as HTMLElement;
    expect([...period.querySelectorAll('label span')].map((label) => label.textContent?.trim()))
      .toEqual(['Début :', 'Fin :']);
    expect([...period.querySelectorAll<HTMLInputElement>('input[type="datetime-local"]')].map((input) => input.value))
      .toEqual(['', '']);
  });

  it('keeps the product immutable and shows its normal price in Edit', async () => {
    const { fixture } = await quantityFixture('KG');
    fixture.componentInstance.audience.set('COMPANY');
    fixture.componentInstance.openEdit(promotion({
      productName: 'Ail AGLIONE x7', reference: 'P166683', normalPriceCents: 3500,
      promotionalPriceCents: 3200, minimumQuantity: 3,
    }));
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog.querySelector('h2')?.textContent).toContain('Modifier la promotion');
    expect(dialog.querySelector('.dialog-header')?.textContent).toContain('Entreprises');
    expect(dialog.querySelector('.product-context')?.textContent).toContain('Ail AGLIONE x7');
    expect(dialog.querySelector('.product-context')?.textContent).toContain('P166683');
    expect(dialog.querySelector('.product-context')?.textContent).toContain('35.00');
    expect(dialog.querySelector('[formcontrolname="productId"]')).toBeNull();
    expect(dialog.querySelector('input[formcontrolname="minimumQuantity"]')).not.toBeNull();
    expect(dialog.querySelector('input[formcontrolname="price"]')).not.toBeNull();
    expect(dialog.querySelectorAll('.period-section input[type="datetime-local"]').length).toBe(2);
  });

  it('distinguishes standard and threshold promotions in the list', async () => {
    const { fixture } = await quantityFixture('KG');
    fixture.componentInstance.items.set([
      promotionRow(),
      { ...promotionRow(), productId: '3', promotion: promotion({ id: '2', productId: '3', minimumQuantity: 3 }) },
    ]);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Promotion standard');
    expect(fixture.nativeElement.textContent).toContain('Dès 3 cond.');
  });

  it('creates standard and threshold payloads with strict quantity validation', async () => {
    const { fixture, api } = await quantityFixture('KG');
    const page = fixture.componentInstance;
    page.openCreate(undefined, promotionRow());
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('input[formcontrolname="minimumQuantity"]')).toBeNull();
    page.form.controls.price.setValue('4.00');
    api.create.and.returnValue(of(promotion()));
    page.save();
    expect(api.create.calls.mostRecent().args[0].minimumQuantity).toBeNull();

    page.openCreate(undefined, promotionRow());
    page.form.controls.mode.setValue('THRESHOLD');
    page.form.controls.price.setValue('4.00');
    fixture.detectChanges();
    const quantity = fixture.nativeElement.querySelector('input[formcontrolname="minimumQuantity"]') as HTMLInputElement;
    expect(quantity.min).toBe('1');
    expect(quantity.step).toBe('1');
    for (const invalid of ['', '0', '-1', '1.5', '2.25', 'texte']) {
      page.form.controls.minimumQuantity.setValue(invalid);
      expect(page.form.controls.minimumQuantity.invalid).withContext(invalid).toBeTrue();
      expect(page.formReady()).withContext(invalid).toBeFalse();
    }
    for (const valid of ['1', '2', '3', '10']) {
      page.form.controls.minimumQuantity.setValue(valid);
      expect(page.form.controls.minimumQuantity.valid).withContext(valid).toBeTrue();
    }
    page.form.controls.minimumQuantity.setValue('3');
    page.form.controls.price.setValue('35.00');
    expect(page.formReady()).toBeFalse();
    page.form.controls.price.setValue('35.01');
    expect(page.formReady()).toBeFalse();
    page.form.controls.price.setValue('4.00');
    page.form.controls.minimumQuantity.setValue('3');
    api.create.and.returnValue(of(promotion({ minimumQuantity: 3 })));
    page.save();
    expect(api.create.calls.mostRecent().args[0]).toEqual(jasmine.objectContaining({
      minimumQuantity: 3,
      promotionalPriceNetCents: 400,
    }));
  });

  it('opens the correct edit mode and sends explicit null when threshold becomes standard', async () => {
    const { fixture, api } = await quantityFixture('KG');
    const page = fixture.componentInstance;
    page.openEdit(promotion({ minimumQuantity: 3 }));
    fixture.detectChanges();
    expect(page.form.controls.mode.value).toBe('THRESHOLD');
    expect(page.form.controls.minimumQuantity.value).toBe('3');
    page.form.controls.mode.setValue('STANDARD');
    api.update.and.returnValue(of(promotion()));
    page.save();
    expect(api.update.calls.mostRecent().args[1].minimumQuantity).toBeNull();

    page.openEdit(promotion());
    expect(page.form.controls.mode.value).toBe('STANDARD');
  });

  for (const test of [
    { unit: 'KG', quantity: '3 cond.', suffix: '/kg', accessible: 'par kilogramme' },
    { unit: 'PIECE', quantity: '3 pièces', suffix: '/pièce', accessible: 'par pièce' },
    { unit: 'COLIS', quantity: '3 colis', suffix: '/colis', accessible: 'par colis' },
    { unit: 'BOUTEILLE', quantity: '3 bouteilles', suffix: '/bouteille', accessible: 'par bouteille' },
  ]) {
    it(`renders an accessible ${test.unit} price preview`, async () => {
      const { fixture } = await quantityFixture(test.unit);
      fixture.componentInstance.openEdit(promotion({
        productName: 'Ail AGLIONE x7',
        normalPriceCents: 3500,
        promotionalPriceCents: 3150,
        minimumQuantity: 3,
      }));
      fixture.detectChanges();
      const preview = fixture.nativeElement.querySelector('.promotion-preview') as HTMLElement;
      expect(preview.textContent).toContain(`Dès ${test.quantity}`);
      expect(preview.querySelector('del')?.textContent).toBe(`CHF 35.00${test.suffix}`);
      expect(preview.querySelector('strong')?.textContent).toBe(`CHF 31.50${test.suffix}`);
      expect(preview.getAttribute('aria-label')).toContain(test.accessible);
    });
  }

  it('updates the preview dynamically for CHF 5.95 and minimum one', async () => {
    const { fixture } = await quantityFixture('KG');
    const page = fixture.componentInstance;
    page.openEdit(promotion({ normalPriceCents: 3500, promotionalPriceCents: 3150, minimumQuantity: 3 }));
    page.form.controls.price.setValue('5.95');
    page.form.controls.minimumQuantity.setValue('1');
    fixture.detectChanges();
    const preview = fixture.nativeElement.querySelector('.promotion-preview') as HTMLElement;
    expect(preview.textContent).toContain('Dès 1 cond.');
    expect(preview.querySelector('strong')?.textContent).toBe('CHF 5.95/kg');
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

function promotion(overrides: Partial<AdminPromotion> = {}): AdminPromotion {
  return {
    id: '1',
    productId: '2',
    reference: 'REF',
    productName: 'Produit',
    normalPriceCents: 500,
    promotionalPriceCents: 400,
    minimumQuantity: null,
    active: true,
    startsAt: null,
    endsAt: null,
    status: 'EFFECTIVE',
    effective: true,
    createdAt: new Date(),
    updatedAt: new Date(),
    ...overrides,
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

async function quantityFixture(unit: string) {
  const api = jasmine.createSpyObj<AdminPromotionsApiService>('AdminPromotionsApiService', ['list', 'create', 'update', 'disable']);
  api.list.and.returnValue(of({ items: [promotionRow()], page: 1, limit: 40, total: 1n }));
  const productsApi = jasmine.createSpyObj<AdminProductsApiService>('AdminProductsApiService', ['search', 'getProduct']);
  productsApi.search.and.returnValue(of([]));
  productsApi.getProduct.and.returnValue(of(productDetail(unit)));
  await TestBed.configureTestingModule({
    imports: [AdminPromotionsPage],
    providers: [provideRouter([]), { provide: AdminPromotionsApiService, useValue: api }, { provide: AdminProductsApiService, useValue: productsApi }],
  }).compileComponents();
  const fixture = TestBed.createComponent(AdminPromotionsPage);
  fixture.detectChanges();
  return { fixture, api, productsApi };
}

function productDetail(unit: string): AdminProductDetail {
  return {
    id: '2', reference: 'REF', name: 'Ail AGLIONE x7', detail: null,
    categoryId: '1', categoryName: 'Épicerie', subcategoryId: '2', subcategoryName: 'Standard',
    priceCents: 3500, unit, unitQuantity: null, unitContentValue: null, unitContentUnit: null,
    weightKg: unit === 'KG' ? '1.500' : null, origin: null, taxCategoryId: '3', taxCategoryName: 'TVA', taxRate: '8.10',
    minimumStock: '0.000', active: true, currentStock: '7.000', createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z', imageUrl: '/admin/products/2/image', hasCustomImage: false,
  };
}

function visibleButton(root: HTMLElement, label: string): HTMLButtonElement {
  return Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find(
    (button) => button.textContent?.trim() === label && button.getClientRects().length > 0,
  ) as HTMLButtonElement;
}
