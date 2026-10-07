import { HttpErrorResponse } from '@angular/common/http';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';
import { of, Subject, throwError } from 'rxjs';

import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { FormatService } from '../../../../core/i18n/format.service';
import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { SessionState } from '../../../../core/session/session-state';
import { FoodShopMascotComponent } from '../../../../shared/foodshop-mascot/foodshop-mascot';
import { CART_LOCAL_STORAGE } from '../../data-access/cart-storage';
import { CheckoutApiService } from '../../data-access/checkout-api.service';
import { CheckoutResult } from '../../data-access/checkout-api.models';
import { CartValidationApiService } from '../../data-access/cart-validation-api.service';
import { EmployeeCompaniesApiService } from '../../data-access/employee-companies-api.service';
import { CatalogProduct } from '../../models/catalog.models';
import { ShopContextService } from '../../shell/shop-context';
import { ShopHeader } from '../../shell/shop-header/shop-header';
import { ShopPrimaryNavigation } from '../../shell/shop-primary-navigation/shop-primary-navigation';
import { ShopSessionCoordinator } from '../../shell/shop-session-coordinator';
import { ShopUserMenu } from '../../shell/shop-user-menu/shop-user-menu';
import { CartState } from '../../state/cart-state';
import { QuantityInput } from '../../shared/quantity-input/quantity-input';
import { CartPage } from './cart';

// Storage, session, Company context and API doubles recreate the complete checkout orchestration, including pending-state locks and idempotency boundaries.
describe('CartPage', () => {
  let authApi: jasmine.SpyObj<AuthApiService>;
  let employeeCompaniesApi: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let cart: CartState;
  let shopSession: ShopSessionCoordinator;
  let shopContext: ShopContextService;
  let session: SessionState;
  let checkoutApi: jasmine.SpyObj<CheckoutApiService>;
  let cartValidationApi: jasmine.SpyObj<CartValidationApiService>;
  let router: Router;
  let storage: MemoryStorage;

  beforeEach(async () => {
    authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['logout']);
    employeeCompaniesApi = jasmine.createSpyObj<EmployeeCompaniesApiService>(
      'EmployeeCompaniesApiService',
      ['listEmployeeCompanies'],
    );
    checkoutApi = jasmine.createSpyObj<CheckoutApiService>('CheckoutApiService', [
      'checkout',
      'newIdempotencyKey',
    ]);
    checkoutApi.newIdempotencyKey.and.returnValue('attempt-1');
    cartValidationApi = jasmine.createSpyObj<CartValidationApiService>('CartValidationApiService', [
      'validate',
    ]);
    cartValidationApi.validate.and.callFake((lines) =>
      of({ products: lines.map(productFromLine), unavailableProductIds: [] }),
    );
    storage = new MemoryStorage();
    await TestBed.configureTestingModule({
      imports: [CartPage],
      providers: [
        provideRouter([{ path: '**', component: RouteStub }]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
        { provide: AuthApiService, useValue: authApi },
        { provide: CheckoutApiService, useValue: checkoutApi },
        { provide: CartValidationApiService, useValue: cartValidationApi },
        { provide: EmployeeCompaniesApiService, useValue: employeeCompaniesApi },
        { provide: CART_LOCAL_STORAGE, useValue: storage },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    session = TestBed.inject(SessionState);
    session.setAuthenticated({
      userId: '42',
      email: 'person@example.invalid',
      role: 'USER',
      customerType: 'INDIVIDUAL',
    });
    cart = TestBed.inject(CartState);
    shopSession = TestBed.inject(ShopSessionCoordinator);
    shopContext = TestBed.inject(ShopContextService);
    cart.attachUser('42');
    router = TestBed.inject(Router);
  });

  it('shows the empty state and a catalogue return action', () => {
    const synchronize = spyOn(shopSession, 'synchronizeCart').and.callThrough();
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(synchronize).toHaveBeenCalledOnceWith();
    expect(fixture.nativeElement.textContent).toContain('Votre panier est vide.');
    expect(fixture.nativeElement.textContent).toContain('Total HT');
    expect(fixture.nativeElement.textContent).toContain('0.00 CHF');
    expect(linkTo(fixture.nativeElement, '/shop')).toBeTruthy();
    expect(fixture.debugElement.queryAll(By.directive(FoodShopMascotComponent))).toHaveSize(1);
    expect(fixture.nativeElement.textContent).not.toContain('Vider le panier');
    expect(fixture.nativeElement.textContent).not.toContain('Commander');
  });

  it('renders the common Shop shell with Cart active and no Catalog-only controls', async () => {
    await router.navigateByUrl('/shop/cart');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(fixture.debugElement.queryAll(By.directive(ShopHeader))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopPrimaryNavigation))).toHaveSize(1);
    expect(fixture.debugElement.queryAll(By.directive(ShopUserMenu))).toHaveSize(1);
    expect(fixture.nativeElement.querySelector('.cart-toolbar')).toBeNull();
    expect(fixture.nativeElement.querySelector('.search-field')).toBeNull();
    expect(fixture.nativeElement.querySelector('.mobile-categories-button')).toBeNull();
    expect(fixture.nativeElement.querySelector('.cart-action')?.getAttribute('aria-current')).toBe(
      'page',
    );
    expect(fixture.nativeElement.querySelector('.profile-content')).toBeNull();
  });

  it('forwards checkoutPending dynamically to the single user menu logout guard', () => {
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const header = fixture.debugElement.query(By.directive(ShopHeader)).componentInstance as ShopHeader;
    const navigation = fixture.debugElement.query(
      By.directive(ShopPrimaryNavigation),
    ).componentInstance as ShopPrimaryNavigation;
    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;

    expect(header.logoutDisabled()).toBeFalse();
    expect(navigation.logoutDisabled()).toBeFalse();
    expect(menu.logoutDisabled()).toBeFalse();

    fixture.componentInstance.checkoutPending.set(true);
    fixture.detectChanges();
    expect(header.logoutDisabled()).toBeTrue();
    expect(navigation.logoutDisabled()).toBeTrue();
    expect(menu.logoutDisabled()).toBeTrue();
    menu.logout(new MouseEvent('click'));
    expect(authApi.logout).not.toHaveBeenCalled();

    fixture.componentInstance.checkoutPending.set(false);
    fixture.detectChanges();
    expect(header.logoutDisabled()).toBeFalse();
    expect(navigation.logoutDisabled()).toBeFalse();
    expect(menu.logoutDisabled()).toBeFalse();
  });

  it('keeps the Cart content usable across mobile and desktop shell widths', () => {
    cart.setQuantity(product('1'), '2');
    const originalWidth = window.innerWidth;
    const originalHeight = window.innerHeight;
    for (const width of [320, 390, 512, 513, 768]) {
      window.resizeTo(width, 800);
      const fixture = TestBed.createComponent(CartPage);
      fixture.detectChanges();
      const shell = fixture.nativeElement.querySelector('.cart-shell') as HTMLElement;
      const content = fixture.nativeElement.querySelector('.cart-content') as HTMLElement;
      expect(shell.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
      expect(content).toBeTruthy();
      expect(fixture.nativeElement.querySelector('.cart-summary')).toBeTruthy();
      fixture.destroy();
    }
    window.resizeTo(originalWidth, originalHeight);
  });

  it('restores the persisted cart before the initial revalidation', () => {
    cart.setQuantity(product('1'), '3');
    cart.detachUser();
    cartValidationApi.validate.calls.reset();
    expect(cart.isEmpty()).toBeTrue();

    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(cart.lineFor('1')?.quantity).toBe('3');
    expect(cartValidationApi.validate).toHaveBeenCalledTimes(1);
    const [lines, companyId] = cartValidationApi.validate.calls.mostRecent().args;
    expect(lines.map((line) => [line.productId, line.quantity])).toEqual([['1', '3']]);
    expect(companyId).toBeNull();
  });

  it('renders stored lines in order with their exact snapshot fields', () => {
    cart.setQuantity(product('1', { promotional: true }), '2');
    cart.setQuantity(product('2', { unit: 'PIECE' }), '5');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    const lines = [...fixture.nativeElement.querySelectorAll('.cart-line')] as HTMLElement[];
    expect(lines.length).toBe(2);
    expect(fixture.debugElement.queryAll(By.directive(FoodShopMascotComponent))).toHaveSize(0);
    expect(lines[0].textContent).toContain('Produit 1');
    expect(lines[0].textContent).toContain('REF-1');
    expect(lines[0].textContent).toContain('kg');
    expect(lines[0].querySelector('.product-meta')).toBeTruthy();
    expect(lines[0].textContent).toContain('Promo');
    expect(lines[0].textContent).toContain('4.50 CHF HT');
    expect(lines[0].textContent).toContain('9.00 CHF HT');
    expect(lines[0].querySelector('.price-cell strong')?.getAttribute('aria-label')).toBe(
      'Prix unitaire HT 4.50 CHF',
    );
    expect(lines[0].querySelector('.subtotal-cell strong')?.getAttribute('aria-label')).toBe(
      'Sous-total HT 9.00 CHF',
    );
    expect((lines[0].querySelector('img') as HTMLImageElement).src).toContain(
      '/catalog/products/1/image/320',
    );
    expect((lines[0].querySelector('img') as HTMLImageElement).src).not.toContain(
      '/catalog/products/1/image?',
    );
    expect((lines[0].querySelector('img') as HTMLImageElement).getAttribute('decoding')).toBe(
      'async',
    );
    expect((lines[0].querySelector('input') as HTMLInputElement).value).toBe('2');
    expect(lines[1].textContent).toContain('Produit 2');
    expect(lines[1].textContent).toContain('pièce');
    expect(fixture.nativeElement.textContent).toContain('Prix unitaire HT');
    expect(fixture.nativeElement.textContent).toContain('Sous-total HT');
    expect(fixture.nativeElement.textContent).toContain('Total HT');
    expect(fixture.nativeElement.textContent).toContain('31.50 CHF');
    expect(fixture.nativeElement.textContent).not.toContain('Total indicatif TTC');
    const checkout = buttonWithText(fixture.nativeElement, 'Commander');
    expect(checkout.disabled).toBeFalse();
    expect(checkout.getAttribute('aria-describedby')).toBe('checkout-preparation');
  });

  it('renders the exact PACKAGE_V2 KG package details and CHF 105 total', () => {
    cart.setQuantity(
      withPrice(product('1', { weightKg: '1.500' }), 3500, 3500, false),
      '2',
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const line = fixture.nativeElement.querySelector('.cart-line') as HTMLElement;
    expect(line.textContent).toContain('2 conditionnements');
    expect(line.textContent).toContain('1,5 kg/cond.');
    expect(line.textContent).toContain('Poids total 3 kg');
    expect(line.textContent).toContain('35.00 CHF HT / kg');
    expect(line.textContent).toContain('105.00 CHF HT');
    expect(fixture.nativeElement.querySelector('.summary-total')?.textContent).toContain(
      '105.00 CHF',
    );
    expect(fixture.nativeElement.querySelector('.summary-copy')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.summary-checkout')).toBeTruthy();
  });

	it('uses only server revalidation for the KG threshold transitions 2 to 3 to 2', () => {
		const normal = withPrice(product('1', { weightKg: '1.500' }), 3500, 3500, false);
		const threshold = withPrice(normal, 3500, 3150, true);
		cart.setQuantity(normal, '2');
		cartValidationApi.validate.and.returnValues(
			of({ products: [normal], unavailableProductIds: [] }),
			of({ products: [threshold], unavailableProductIds: [] }),
			of({ products: [normal], unavailableProductIds: [] }),
		);
		const fixture = TestBed.createComponent(CartPage);
		fixture.detectChanges();
		expect(fixture.nativeElement.textContent).toContain('35.00 CHF HT / kg');
		expect(fixture.nativeElement.textContent).toContain('Poids total 3 kg');
		expect(fixture.nativeElement.textContent).toContain('105.00 CHF HT');

		fixture.componentInstance.updateQuantity('1', '3');
		fixture.detectChanges();
		expect(fixture.nativeElement.textContent).toContain('31.50 CHF HT / kg');
		expect(fixture.nativeElement.textContent).toContain('Poids total 4,5 kg');
		expect(fixture.nativeElement.textContent).toContain('141.75 CHF HT');

		fixture.componentInstance.updateQuantity('1', '2');
		fixture.detectChanges();
		expect(fixture.nativeElement.textContent).toContain('35.00 CHF HT / kg');
		expect(fixture.nativeElement.textContent).toContain('Poids total 3 kg');
		expect(fixture.nativeElement.textContent).toContain('105.00 CHF HT');
		expect(cartValidationApi.validate).toHaveBeenCalledTimes(3);
	});

	for (const unit of ['PIECE', 'COLIS', 'BOUTEILLE'] as const) {
		it(`adopts the server threshold price for ${unit}`, () => {
			const normal = withPrice(product('1', { unit }), 400, 400, false);
			const threshold = withPrice(normal, 400, 350, true);
			cart.setQuantity(normal, '2');
			cartValidationApi.validate.and.returnValues(
				of({ products: [normal], unavailableProductIds: [] }),
				of({ products: [threshold], unavailableProductIds: [] }),
			);
			const fixture = TestBed.createComponent(CartPage);
			fixture.detectChanges();
			fixture.componentInstance.updateQuantity('1', '3');
			fixture.detectChanges();
			expect(cart.lineFor('1')?.effectiveNetCents).toBe(350);
			expect(cart.lineFor('1')?.isPromotional).toBeTrue();
			expect(fixture.nativeElement.textContent).toContain('3.50 CHF HT');
			fixture.destroy();
			cart.clear();
		});
	}

	it('ignores a late q2 price after the authoritative q3 response', () => {
		const oldQ2 = new Subject<import('../../data-access/cart-validation-api.mapper').CartValidationResult>();
		const normal = withPrice(product('1', { weightKg: '1.500' }), 3500, 3500, false);
		const threshold = withPrice(normal, 3500, 3150, true);
		cart.setQuantity(normal, '2');
		cartValidationApi.validate.and.returnValues(
			oldQ2,
			of({ products: [threshold], unavailableProductIds: [] }),
		);
		const fixture = TestBed.createComponent(CartPage);
		fixture.detectChanges();
		fixture.componentInstance.updateQuantity('1', '3');
		fixture.detectChanges();
		oldQ2.next({ products: [normal], unavailableProductIds: [] });
		fixture.detectChanges();
		expect(cart.lineFor('1')?.quantity).toBe('3');
		expect(cart.lineFor('1')?.effectiveNetCents).toBe(3150);
		expect(fixture.nativeElement.textContent).toContain('141.75 CHF HT');
	});

  it('renders discrete unit quantities, price bases and totals', () => {
    cart.setQuantity(withPrice(product('1', { unit: 'PIECE' }), 400, 400, false), '3');
    cart.setQuantity(withPrice(product('2', { unit: 'COLIS' }), 2500, 2500, false), '2');
    cart.setQuantity(withPrice(product('3', { unit: 'BOUTEILLE' }), 350, 350, false), '6');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('3 pièces');
    expect(text).toContain('4.00 CHF HT / pièce');
    expect(text).toContain('12.00 CHF HT');
    expect(text).toContain('2 colis');
    expect(text).toContain('25.00 CHF HT / colis');
    expect(text).toContain('50.00 CHF HT');
    expect(text).toContain('6 bouteilles');
    expect(text).toContain('3.50 CHF HT / bouteille');
    expect(text).toContain('21.00 CHF HT');
  });

  it('replaces stale KG weight with the authoritative validation weight', () => {
    cart.setQuantity(product('1', { weightKg: '1.400' }), '2');
    cartValidationApi.validate.and.returnValue(
      of({ products: [product('1', { weightKg: '1.500' })], unavailableProductIds: [] }),
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    expect(cart.lineFor('1')?.weightKg).toBe('1.500');
    expect(fixture.nativeElement.textContent).toContain('1,5 kg/cond.');
    expect(fixture.nativeElement.textContent).toContain('Poids total 3 kg');
  });

  it('uses the authoritative thumbnail after cart validation without losing the original', () => {
    cart.setQuantity(product('1'), '2');
    cartValidationApi.validate.and.returnValue(
      of({
        products: [
          {
            ...product('1'),
            imageUrl: '/catalog/products/1/image?v=original-current',
            thumbnailUrl: '/catalog/products/1/image/320?v=thumbnail-current',
          },
        ],
        unavailableProductIds: [],
      }),
    );

    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const image = fixture.nativeElement.querySelector('.cart-line img') as HTMLImageElement;

    expect(cart.lineFor('1')?.imageUrl).toBe(
      '/catalog/products/1/image?v=original-current',
    );
    expect(cart.lineFor('1')?.thumbnailUrl).toBe(
      '/catalog/products/1/image/320?v=thumbnail-current',
    );
    expect(image.getAttribute('src')).toBe(
      '/catalog/products/1/image/320?v=thumbnail-current',
    );
  });

  it('falls back to a historical original and hides a broken image without retrying', () => {
    const historical = { ...product('1'), thumbnailUrl: null };
    cart.setQuantity(historical, '1');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const image = fixture.nativeElement.querySelector('.cart-line img') as HTMLImageElement;

    expect(image.getAttribute('src')).toBe('/api/catalog/products/1/image');
    image.dispatchEvent(new Event('error'));
    fixture.detectChanges();

    expect(image.hidden).toBeTrue();
    expect(image.getAttribute('src')).toBe('/api/catalog/products/1/image');
  });

  it('does not create an image request when both cart image URLs are absent', () => {
    cart.setQuantity({ ...product('1'), imageUrl: '', thumbnailUrl: null }, '1');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.cart-line img')).toBeNull();
  });

  it('replaces a stored price with the current promotional price on entry', () => {
    cart.setQuantity(product('1'), '2');
    cartValidationApi.validate.and.returnValue(
      of({ products: [withPrice(product('1'), 1000, 800, true)], unavailableProductIds: [] }),
    );

    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(cart.lineFor('1')?.effectiveNetCents).toBe(800);
    expect(cart.lineFor('1')?.isPromotional).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('8.00 CHF HT');
    expect(fixture.nativeElement.textContent).toContain('16.00 CHF');
    expect(JSON.parse(storage.getItem('foodshop_cart:v1:42') ?? '').lines[0].effectiveNetCents).toBe(800);
  });

  it('removes a stale promotion and adopts the current publication price', () => {
    cart.setQuantity(product('1', { promotional: true }), '1');
    cartValidationApi.validate.and.returnValue(
      of({ products: [withPrice(product('1'), 1155, 1155, false)], unavailableProductIds: [] }),
    );

    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(cart.lineFor('1')?.effectiveNetCents).toBe(1155);
    expect(cart.lineFor('1')?.isPromotional).toBeFalse();
    expect(fixture.nativeElement.textContent).toContain('11.55 CHF HT');
    expect(fixture.nativeElement.textContent).not.toContain('Promo');
  });

  for (const test of [
    { label: 'a modified promotion', cents: 750, displayed: '7.50 CHF HT' },
    { label: 'the real 11.55 to 9.95 scenario', cents: 995, displayed: '9.95 CHF HT' },
  ]) {
    it(`adopts ${test.label} without removing and re-adding the product`, () => {
      cart.setQuantity(product('1', { promotional: true }), '1');
      cartValidationApi.validate.and.returnValue(
        of({ products: [withPrice(product('1'), 1000, test.cents, true)], unavailableProductIds: [] }),
      );

      const fixture = TestBed.createComponent(CartPage);
      fixture.detectChanges();

      expect(cart.lineCount()).toBe(1);
      expect(cart.lineFor('1')?.effectiveNetCents).toBe(test.cents);
      expect(fixture.nativeElement.textContent).toContain(test.displayed);
    });
  }

  it('hides stale amounts, blocks Checkout, and offers a successful retry', () => {
    cart.setQuantity(product('1'), '1');
    cartValidationApi.validate.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      of({ products: [withPrice(product('1'), 700, 700, false)], unavailableProductIds: [] }),
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Impossible de vérifier les prix');
    expect(fixture.nativeElement.textContent).not.toContain('4.50 CHF HT');
    expect(buttonWithText(fixture.nativeElement, 'Commander').disabled).toBeTrue();

    buttonWithText(fixture.nativeElement, 'Réessayer').click();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('7.00 CHF HT');
    expect(buttonWithText(fixture.nativeElement, 'Commander').disabled).toBeFalse();
  });

  it('marks an invisible or insufficient-stock product unavailable without leaking metadata', () => {
    cart.setQuantity(product('1'), '2');
    cartValidationApi.validate.and.returnValue(
      of({ products: [], unavailableProductIds: ['1'] }),
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Produit indisponible');
    expect(fixture.nativeElement.textContent).not.toContain('4.50 CHF HT');
    expect(buttonWithText(fixture.nativeElement, 'Commander').disabled).toBeTrue();
    expect(cart.lineFor('1')?.quantity).toBe('2');
  });

  it('blocks Checkout when the current stock is below the requested quantity', () => {
    cart.setQuantity(product('1'), '2');
    cartValidationApi.validate.and.returnValue(
      of({ products: [{ ...product('1'), available: false }], unavailableProductIds: [] }),
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('stock insuffisant');
    expect(buttonWithText(fixture.nativeElement, 'Commander').disabled).toBeTrue();
  });

  it('ignores a late response after the Employee changes Company context', () => {
    const oldResponse = new Subject<import('../../data-access/cart-validation-api.mapper').CartValidationResult>();
    selectEmployeeCompany('10', ['10', '20']);
    cart.setQuantity(product('1'), '1');
    cartValidationApi.validate.and.returnValues(
      oldResponse,
      of({ products: [withPrice(product('2'), 900, 900, false)], unavailableProductIds: [] }),
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    expect(shopContext.selectCompany('20')).toBeTrue();
    TestBed.flushEffects();
    cart.setQuantity(product('2'), '1');
    fixture.componentInstance.revalidateCart();
    oldResponse.next({ products: [withPrice(product('1'), 100, 100, true)], unavailableProductIds: [] });
    fixture.detectChanges();

    expect(cart.activeCompanyId()).toBe('20');
    expect(cart.lineFor('2')?.effectiveNetCents).toBe(900);
    expect(cart.lineFor('1')).toBeNull();
  });

  it('keeps the private route, Employee Company binding and cart values across all languages', async () => {
    selectEmployeeCompany('10', ['10']);
    cart.setQuantity(product('1', { unit: 'PIECE' }), '2');
    await router.navigateByUrl('/shop/cart');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const locale = TestBed.inject(LocaleService);
    const format = TestBed.inject(FormatService);
    const fingerprint = cart.validationFingerprint();
    const stored = storage.getItem('foodshop_cart:v1:42:company:10');
    const expected = {
      fr: { title: 'Panier', unit: '2 pièces' },
      de: { title: 'Warenkorb', unit: '2 Stück' },
      it: { title: 'Carrello', unit: '2 pezzi' },
      en: { title: 'Cart', unit: '2 pieces' },
    } as const;

    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent as string;
      expect(fixture.nativeElement.querySelector('h1')?.textContent?.trim())
        .withContext(language)
        .toBe(expected[language].title);
      expect(text).withContext(language).toContain(expected[language].unit);
      expect(text).withContext(language).toContain(format.formatCurrency(900));
      expect(text).withContext(language).toContain('Produit 1');
      expect(router.url).withContext(language).toBe('/shop/cart');
      expect(cart.lineFor('1')?.quantity).withContext(language).toBe('2');
      expect(cart.activeCompanyId()).withContext(language).toBe('10');
      expect(cart.validationFingerprint()).withContext(language).toBe(fingerprint);
      expect(storage.getItem('foodshop_cart:v1:42:company:10')).withContext(language).toBe(stored);
    }
  });

  it('updates a quantity through the shared QuantityInput and persists it', () => {
    cart.setQuantity(product('1'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;

    input.value = '5';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(cart.lineFor('1')?.quantity).toBe('5');
    expect(JSON.parse(storage.getItem('foodshop_cart:v1:42') ?? '').lines[0].quantity).toBe('5');
    expect(fixture.nativeElement.textContent).toContain('22.50 CHF');
  });

  it('wires allowZero and keeps an empty draft until blur restores the committed quantity', () => {
    cart.setQuantity(product('1'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const quantity = fixture.debugElement.query(By.directive(QuantityInput))
      .componentInstance as QuantityInput;
    const input = fixture.nativeElement.querySelector('.cart-line input') as HTMLInputElement;
    const validationCalls = cartValidationApi.validate.calls.count();

    expect(quantity.allowZero()).toBeTrue();
    input.dispatchEvent(new Event('focus'));
    input.value = '';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(input.value).toBe('');
    expect(cart.lineFor('1')?.quantity).toBe('2');
    expect(cart.lineCount()).toBe(1);
    expect(cartValidationApi.validate).toHaveBeenCalledTimes(validationCalls);
    expect(fixture.nativeElement.textContent).not.toContain('Quantité minimale : 1.');

    input.dispatchEvent(new Event('blur'));
    fixture.detectChanges();
    expect(input.value).toBe('2');
  });

  for (const unit of ['PIECE', 'COLIS', 'BOUTEILLE', 'KG'] as const) {
    it(`removes the last ${unit} line on explicit zero without validating an empty cart`, () => {
      cart.setQuantity(product('1', { unit }), '2');
      const fixture = TestBed.createComponent(CartPage);
      fixture.detectChanges();
      const validationCalls = cartValidationApi.validate.calls.count();
      const input = fixture.nativeElement.querySelector('.cart-line input') as HTMLInputElement;

      input.value = '0';
      input.dispatchEvent(new Event('input'));
      fixture.detectChanges();

      expect(cart.isEmpty()).toBeTrue();
      expect(cart.lineCount()).toBe(0);
      expect(storage.getItem('foodshop_cart:v1:42')).toBeNull();
      expect(cartValidationApi.validate).toHaveBeenCalledTimes(validationCalls);
      expect(fixture.nativeElement.textContent).toContain('Votre panier est vide.');
      expect(fixture.debugElement.queryAll(By.directive(FoodShopMascotComponent))).toHaveSize(1);
    });
  }

  it('removes only the zeroed line, validates the remainder and keeps it after reload', () => {
    cart.setQuantity(product('1'), '2');
    cart.setQuantity(product('2', { unit: 'PIECE' }), '4');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const inputs = [...fixture.nativeElement.querySelectorAll('.cart-line input')] as HTMLInputElement[];

    inputs[0].value = '00';
    inputs[0].dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(cart.lineFor('1')).toBeNull();
    expect(cart.lineFor('2')?.quantity).toBe('4');
    expect(cart.lineCount()).toBe(1);
    const persisted = JSON.parse(storage.getItem('foodshop_cart:v1:42') ?? '').lines;
    expect(persisted.map((line: { productId: string; quantity: string }) => [line.productId, line.quantity]))
      .toEqual([['2', '4']]);
    const [validatedLines] = cartValidationApi.validate.calls.mostRecent().args;
    expect(validatedLines.map((line) => [line.productId, line.quantity])).toEqual([['2', '4']]);

    cart.detachUser();
    cart.attachUser('42');
    expect(cart.lineFor('1')).toBeNull();
    expect(cart.lineFor('2')?.quantity).toBe('4');
  });

  it('ignores an in-flight A+B validation after A is removed', () => {
    cart.setQuantity(product('1'), '2');
    cart.setQuantity(product('2', { unit: 'PIECE' }), '4');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const oldResponse = new Subject<
      import('../../data-access/cart-validation-api.mapper').CartValidationResult
    >();
    cartValidationApi.validate.and.returnValues(
      oldResponse,
      of({ products: [product('2', { unit: 'PIECE' })], unavailableProductIds: [] }),
    );

    fixture.componentInstance.revalidateCart();
    fixture.componentInstance.updateQuantity('1', '0');
    oldResponse.next({
      products: [
        withPrice(product('1'), 100, 100, true),
        withPrice(product('2', { unit: 'PIECE' }), 900, 900, false),
      ],
      unavailableProductIds: [],
    });
    fixture.detectChanges();

    expect(cart.lineFor('1')).toBeNull();
    expect(cart.lineFor('2')?.quantity).toBe('4');
    expect(cart.lineFor('2')?.effectiveNetCents).toBe(450);
    expect(cart.lineCount()).toBe(1);
    expect(cartValidationApi.validate.calls.mostRecent().args[0].map((line) => line.productId))
      .toEqual(['2']);
  });

  it('rejects a fractional KG package quantity without changing persistence', () => {
    cart.setQuantity(product('1'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;

    input.value = '3.5';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(cart.lineFor('1')?.quantity).toBe('2');
    expect(JSON.parse(storage.getItem('foodshop_cart:v1:42') ?? '').lines[0].quantity).toBe('2');
    expect(fixture.nativeElement.textContent).toContain('Quantité entière requise.');
  });

  for (const identity of [
    { label: 'Individual', role: 'USER' as const, customerType: 'INDIVIDUAL' as const },
    { label: 'Company', role: 'USER' as const, customerType: 'COMPANY' as const },
    { label: 'Employee', role: 'EMPLOYEE' as const, customerType: 'INDIVIDUAL' as const },
  ]) {
    it(`uses the effective HT publication price for ${identity.label}`, () => {
      if (identity.role === 'EMPLOYEE') {
        selectEmployeeCompany('10', ['10']);
      } else {
        TestBed.inject(SessionState).setAuthenticated({
          userId: '42',
          email: 'person@example.invalid',
          role: identity.role,
          customerType: identity.customerType,
        });
      }
      cart.setQuantity(product('1', { promotional: true }), '2');
      const fixture = TestBed.createComponent(CartPage);
      fixture.detectChanges();

      expect(fixture.nativeElement.textContent).toContain('4.50 CHF HT');
      expect(fixture.nativeElement.textContent).toContain('9.00 CHF HT');
      expect(fixture.nativeElement.textContent).toContain('Total HT');
      expect(fixture.nativeElement.textContent).not.toContain('TTC');
    });
  }

  it('removes one line and updates persistent state', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    const remove = fixture.nativeElement.querySelector(
      '[aria-label="Supprimer Produit 1 du panier"]',
    ) as HTMLButtonElement;
    remove.click();
    fixture.detectChanges();

    expect(cart.lineCount()).toBe(1);
    expect(cart.lineFor('1')).toBeNull();
    expect(JSON.parse(storage.getItem('foodshop_cart:v1:42') ?? '').lines[0].productId).toBe(
      '2',
    );
    expect(fixture.nativeElement.textContent).toContain('9.00 CHF');
  });

  it('clears memory and removes the current user storage key', () => {
    cart.setQuantity(product('1'), '1');
    cart.setQuantity(product('2'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    buttonWithText(fixture.nativeElement, 'Vider le panier').click();
    fixture.detectChanges();

    expect(cart.isEmpty()).toBeTrue();
    expect(storage.getItem('foodshop_cart:v1:42')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Votre panier est vide.');
    expect(fixture.debugElement.queryAll(By.directive(FoodShopMascotComponent))).toHaveSize(1);
  });

  it('submits only product identifiers and exact quantity strings, then clears and confirms', async () => {
    cart.setQuantity(product('9007199254740993'), '25');
    checkoutApi.checkout.and.returnValue(of(checkoutResult()));
    spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    buttonWithText(fixture.nativeElement, 'Commander').click();
    await fixture.whenStable();

    expect(checkoutApi.checkout).toHaveBeenCalledWith(
      {
        company_id: null,
        items: [{ product_id: '9007199254740993', quantity: '25' }],
      },
      'attempt-1',
    );
    expect(cart.isEmpty()).toBeTrue();
    expect(storage.getItem('foodshop_cart:v1:42')).toBeNull();
    expect(router.navigate).toHaveBeenCalledWith(['/shop/order-success', 'FS-20260907-ABC'], {
      state: {
        confirmedOrderNumber: 'FS-20260907-ABC',
        confirmedOrderId: '9007199254740993',
        totalTtcCents: '4860',
      },
    });
  });

  it('submits the exact Employee Company cart context without numeric conversion', () => {
    selectEmployeeCompany('9007199254740993', ['9007199254740993']);
    cart.setQuantity(product('7'), '2');
    checkoutApi.checkout.and.returnValue(throwError(() => new HttpErrorResponse({ status: 0 })));
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    buttonWithText(fixture.nativeElement, 'Commander').click();

    expect(checkoutApi.checkout).toHaveBeenCalledWith(
      {
        company_id: '9007199254740993',
        items: [{ product_id: '7', quantity: '2' }],
      },
      'attempt-1',
    );
  });

  it('uses a new idempotency key when the same cart is submitted for another Company', () => {
    checkoutApi.newIdempotencyKey.and.returnValues('company-a', 'company-b');
    checkoutApi.checkout.and.returnValue(throwError(() => new HttpErrorResponse({ status: 0 })));
    selectEmployeeCompany('10', ['10', '20']);
    cart.setQuantity(product('7'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Commander').click();

    expect(shopContext.selectCompany('20')).toBeTrue();
    TestBed.flushEffects();
    cart.setQuantity(product('7'), '2');
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Commander').click();

    expect(checkoutApi.checkout.calls.allArgs().map((args) => [args[0].company_id, args[1]])).toEqual([
      ['10', 'company-a'],
      ['20', 'company-b'],
    ]);
  });

  it('blocks repeated submission and all cart mutations while the request is pending', () => {
    const response = new Subject<CheckoutResult>();
    cart.setQuantity(product('1'), '2');
    checkoutApi.checkout.and.returnValue(response);
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    const checkout = buttonWithText(fixture.nativeElement, 'Commander');
    checkout.click();
    fixture.detectChanges();
    checkout.click();

    expect(checkoutApi.checkout).toHaveBeenCalledTimes(1);
    expect(buttonWithText(fixture.nativeElement, 'Commande en cours…').disabled).toBeTrue();
    expect(buttonWithText(fixture.nativeElement, 'Vider le panier').disabled).toBeTrue();
    expect(buttonWithText(fixture.nativeElement, 'Supprimer').disabled).toBeTrue();
    expect((fixture.nativeElement.querySelector('input') as HTMLInputElement).disabled).toBeTrue();
    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    expect(menu.logoutDisabled()).toBeTrue();
    expect(linkTo(fixture.nativeElement, '/shop')).toBeTruthy();
    expect(cart.lineFor('1')?.quantity).toBe('2');
    expect(storage.getItem('foodshop_cart:v1:42')).not.toBeNull();
  });

  it('does not call Checkout for an empty cart, including a programmatic call', () => {
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    fixture.componentInstance.checkout();
    expect(checkoutApi.checkout).not.toHaveBeenCalled();
  });

  for (const test of [
    { status: 400, code: 'invalid_request', message: 'donnée invalide' },
    { status: 401, code: 'unauthorized', message: 'session a expiré' },
    { status: 403, code: 'csrf_invalid', message: 'vérification de sécurité' },
    { status: 403, code: 'forbidden', message: 'pas autorisé' },
    { status: 404, code: 'not_found', message: 'plus disponible' },
    { status: 409, code: 'conflict', message: 'catalogue ou le stock' },
    { status: 409, code: 'company_shop_closed', message: 'actuellement fermé' },
    { status: 422, code: 'unprocessable_order', message: 'montant minimum' },
    { status: 500, code: 'internal_error', message: 'Impossible d’enregistrer' },
    { status: 0, code: '', message: 'Impossible d’enregistrer' },
  ]) {
    it(`preserves the cart and maps HTTP ${test.status}/${test.code || 'network'}`, () => {
      cart.setQuantity(product('1'), '2');
      checkoutApi.checkout.and.returnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status: test.status,
              error: test.code === '' ? undefined : { error: { code: test.code } },
            }),
        ),
      );
      const fixture = TestBed.createComponent(CartPage);
      fixture.detectChanges();

      buttonWithText(fixture.nativeElement, 'Commander').click();
      fixture.detectChanges();

      expect(cart.lineFor('1')?.quantity).toBe('2');
      expect(storage.getItem('foodshop_cart:v1:42')).not.toBeNull();
      expect(fixture.nativeElement.textContent).toContain(test.message);
      if (test.code !== '') {
        expect(fixture.nativeElement.textContent).not.toContain(test.code);
      }
    });
  }

  for (const identity of [
    { label: 'Company', role: 'USER' as const, customerType: 'COMPANY' as const },
    { label: 'Employee', role: 'EMPLOYEE' as const, customerType: 'INDIVIDUAL' as const },
  ]) {
    it(`shows the controlled closed-Shop message to ${identity.label}`, () => {
      if (identity.role === 'EMPLOYEE') {
        selectEmployeeCompany('10', ['10']);
      } else {
        TestBed.inject(SessionState).setAuthenticated({
          userId: '42',
          email: 'person@example.invalid',
          role: identity.role,
          customerType: identity.customerType,
        });
      }
      cart.setQuantity(product('1'), '2');
      checkoutApi.checkout.and.returnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status: 409,
              error: { error: { code: 'company_shop_closed' } },
            }),
        ),
      );
      const fixture = TestBed.createComponent(CartPage);
      fixture.detectChanges();

      buttonWithText(fixture.nativeElement, 'Commander').click();
      fixture.detectChanges();

      expect(fixture.nativeElement.textContent).toContain('Shop Company est actuellement fermé');
      expect(cart.lineFor('1')?.quantity).toBe('2');
    });
  }

  // A retry represents the same logical checkout, so it must reuse the original key instead of creating a second order attempt.
  it('reuses the same key for a retry of an unchanged request', () => {
    cart.setQuantity(product('1'), '2');
    checkoutApi.checkout.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 0 })),
      of(checkoutResult()),
    );
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    buttonWithText(fixture.nativeElement, 'Commander').click();
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Commander').click();

    expect(checkoutApi.newIdempotencyKey).toHaveBeenCalledTimes(1);
    expect(checkoutApi.checkout.calls.allArgs().map((args) => args[1])).toEqual([
      'attempt-1',
      'attempt-1',
    ]);
  });

  it('keeps the request, cart binding and idempotency attempt across language changes', async () => {
    selectEmployeeCompany('9007199254740993', ['9007199254740993']);
    cart.setQuantity(product('7'), '2');
    checkoutApi.checkout.and.returnValue(throwError(() => new HttpErrorResponse({ status: 0 })));
    await router.navigateByUrl('/shop/cart');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    const locale = TestBed.inject(LocaleService);
    const fingerprint = cart.validationFingerprint();
    const stored = storage.getItem('foodshop_cart:v1:42:company:9007199254740993');
    const request = {
      company_id: '9007199254740993',
      items: [{ product_id: '7', quantity: '2' }],
    };

    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      fixture.componentInstance.checkout();

      expect(checkoutApi.checkout.calls.mostRecent().args).withContext(language).toEqual([
        request,
        'attempt-1',
      ]);
      expect(cart.validationFingerprint()).withContext(language).toBe(fingerprint);
      expect(cart.activeCompanyId()).withContext(language).toBe('9007199254740993');
      expect(storage.getItem('foodshop_cart:v1:42:company:9007199254740993'))
        .withContext(language)
        .toBe(stored);
      expect(router.url).withContext(language).toBe('/shop/cart');
    }

    expect(checkoutApi.newIdempotencyKey).toHaveBeenCalledTimes(1);
    expect(checkoutApi.checkout).toHaveBeenCalledTimes(4);
  });

  function selectEmployeeCompany(companyId: string, companyIds: readonly string[]): void {
    session.setAuthenticated({
      userId: '42',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'INDIVIDUAL',
    });
    employeeCompaniesApi.listEmployeeCompanies.and.returnValue(
      of(companyIds.map((id) => ({ companyId: id, name: `Company ${id}` }))),
    );
    shopContext.initialize();
    expect(shopContext.selectCompany(companyId)).toBeTrue();
    TestBed.flushEffects();
  }

  it('creates a new key if the cart changes after a failed attempt', () => {
    checkoutApi.newIdempotencyKey.and.returnValues('attempt-1', 'attempt-2');
    checkoutApi.checkout.and.returnValue(throwError(() => new HttpErrorResponse({ status: 409 })));
    cart.setQuantity(product('1'), '2');
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Commander').click();

    cart.setExistingQuantity('1', '3');
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Commander').click();

    expect(checkoutApi.checkout.calls.allArgs().map((args) => args[1])).toEqual([
      'attempt-1',
      'attempt-2',
    ]);
  });

  it('keeps the cart empty when the same user attaches again after a successful checkout', () => {
    cart.setQuantity(product('1'), '2');
    checkoutApi.checkout.and.returnValue(of(checkoutResult()));
    spyOn(router, 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();
    buttonWithText(fixture.nativeElement, 'Commander').click();

    cart.detachUser();
    cart.attachUser('42');
    expect(cart.isEmpty()).toBeTrue();
    expect(storage.getItem('foodshop_cart:v1:42')).toBeNull();
    fixture.detectChanges();
    expect(fixture.debugElement.queryAll(By.directive(FoodShopMascotComponent))).toHaveSize(1);
  });

  it('logs out once, resets the Shop context and preserves persistent lines', async () => {
    cart.setQuantity(product('1'), '3');
    const validationResponse = new Subject<
      import('../../data-access/cart-validation-api.mapper').CartValidationResult
    >();
    cartValidationApi.validate.and.returnValue(validationResponse);
    const logoutResponse = new Subject<void>();
    authApi.logout.and.returnValue(logoutResponse);
    const reset = spyOn(shopContext, 'reset').and.callThrough();
    const applyValidation = spyOn(cart, 'applyValidation').and.callThrough();
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    menu.logout(new MouseEvent('click'));

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(menu.logoutPending()).toBeTrue();

    logoutResponse.next();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
    expect(reset).toHaveBeenCalledOnceWith();
    expect(cart.isEmpty()).toBeTrue();
    expect(cart.activeCompanyId()).toBeNull();
    expect(storage.getItem('foodshop_cart:v1:42')).not.toBeNull();
    expect(navigate).toHaveBeenCalledOnceWith('/login');

    validationResponse.next({ products: [product('1')], unavailableProductIds: [] });
    fixture.detectChanges();
    expect(applyValidation).not.toHaveBeenCalled();
    expect(cart.isEmpty()).toBeTrue();

    session.setAuthenticated({
      userId: '42',
      email: 'person@example.invalid',
      role: 'USER',
      customerType: 'INDIVIDUAL',
    });
    shopSession.synchronizeCart();
    expect(cart.lineFor('1')?.quantity).toBe('3');
  });

  it('keeps the visible and persistent cart when logout fails', () => {
    const identity = session.identity();
    cart.setQuantity(product('1'), '3');
    authApi.logout.and.returnValue(throwError(() => new Error('SENSITIVE_DETAIL')));
    const reset = spyOn(shopContext, 'reset').and.callThrough();
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(CartPage);
    fixture.detectChanges();

    const menu = fixture.debugElement.query(By.directive(ShopUserMenu)).componentInstance as ShopUserMenu;
    menu.logout(new MouseEvent('click'));
    fixture.detectChanges();

    expect(authApi.logout).toHaveBeenCalledTimes(1);
    expect(reset).not.toHaveBeenCalled();
    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(identity);
    expect(cart.activeCompanyId()).toBeNull();
    expect(cart.lineCount()).toBe(1);
    expect(storage.getItem('foodshop_cart:v1:42')).not.toBeNull();
    expect(navigate).not.toHaveBeenCalled();
    expect(menu.logoutPending()).toBeFalse();
    expect(menu.logoutError()).toBe('shop.shell.accountMenu.logoutError');
    expect(menu.logoutError()).not.toContain('SENSITIVE_DETAIL');
  });
});

@Component({ template: '' })
class RouteStub {}

function product(
  id: string,
  options: { unit?: CatalogProduct['unit']; promotional?: boolean; weightKg?: string | null } = {},
): CatalogProduct {
  return {
    id,
    reference: `REF-${id}`,
    name: `Produit ${id}`,
    detail: null,
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: 500,
      effectiveNetCents: 450,
      normalGrossCents: 540,
      effectiveGrossCents: 486,
      vatRate: '8.10',
      isPromotional: options.promotional ?? false,
    },
    unit: options.unit ?? 'KG',
    unitQuantity: null,
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: options.weightKg === undefined
      ? (options.unit ?? 'KG') === 'KG' ? '1.000' : null
      : options.weightKg,
    origin: null,
    available: true,
    imageUrl: `/catalog/products/${id}/image`,
    thumbnailUrl: `/catalog/products/${id}/image/320`,
    hasImage: false,
    promotionOffer: null,
  };
}

function productFromLine(line: import('../../models/cart.models').CartLine): CatalogProduct {
  return {
    id: line.productId,
    reference: line.reference,
    name: line.name,
    detail: null,
    categoryId: '10',
    subcategoryId: '11',
    price: {
      normalNetCents: line.effectiveNetCents,
      effectiveNetCents: line.effectiveNetCents,
      normalGrossCents: line.effectiveGrossCents,
      effectiveGrossCents: line.effectiveGrossCents,
      vatRate: '8.10',
      isPromotional: line.isPromotional,
    },
    unit: line.unit,
    unitQuantity: null,
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: line.weightKg,
    origin: null,
    available: true,
    imageUrl: line.imageUrl,
    thumbnailUrl: line.thumbnailUrl ?? null,
    hasImage: false,
    promotionOffer: null,
  };
}

function withPrice(
  source: CatalogProduct,
  normalNetCents: number,
  effectiveNetCents: number,
  promotional: boolean,
): CatalogProduct {
  return {
    ...source,
    price: {
      ...source.price,
      normalNetCents,
      effectiveNetCents,
      isPromotional: promotional,
    },
  };
}

function buttonWithText(root: HTMLElement, text: string): HTMLButtonElement {
  return [...root.querySelectorAll('button')].find((button) =>
    button.textContent?.includes(text),
  ) as HTMLButtonElement;
}

function checkoutResult(): CheckoutResult {
  return {
    orderId: '9007199254740993',
    orderNumber: 'FS-20260907-ABC',
    status: 'PENDING',
    paymentStatus: 'PENDING',
    totalTtcCents: '4860',
  };
}

function linkTo(root: HTMLElement, path: string): HTMLAnchorElement | undefined {
  return [...root.querySelectorAll('a')].find((link) => link.getAttribute('href') === path);
}

class MemoryStorage implements Storage {
  private readonly values = new Map<string, string>();
  get length(): number {
    return this.values.size;
  }
  clear(): void {
    this.values.clear();
  }
  getItem(key: string): string | null {
    return this.values.get(key) ?? null;
  }
  key(index: number): string | null {
    return [...this.values.keys()][index] ?? null;
  }
  removeItem(key: string): void {
    this.values.delete(key);
  }
  setItem(key: string, value: string): void {
    this.values.set(key, value);
  }
}
