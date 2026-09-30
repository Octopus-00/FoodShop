import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { CatalogProduct, CatalogProductUnit } from '../../models/catalog.models';
import { CartState } from '../../state/cart-state';
import { QuantityInput } from './quantity-input';

// A real CartState lets DOM input events prove that validation and clamping mutate the same shared quantity state used by the Shop.
describe('QuantityInput', () => {
  let cart: CartState;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [QuantityInput],
      providers: [
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
    cart = TestBed.inject(CartState);
    cart.clear();
  });

  it('shows zero without creating a cart line', () => {
    const fixture = createComponent(product('1'));
    expect(inputOf(fixture).value).toBe('0');
    expect(cart.isEmpty()).toBeTrue();
  });

  it('shows an existing exact quantity', () => {
    const source = product('1');
    cart.setQuantity(source, '2');
    const fixture = createComponent(source);
    expect(inputOf(fixture).value).toBe('2');
  });

  for (const unit of ['KG', 'PIECE', 'BOUTEILLE', 'COLIS'] as const) {
    it(`commits an integer with the numeric keyboard for ${unit}`, () => {
      const fixture = createComponent(product('1', unit));
      enterValue(fixture, '3');
      expect(cart.lineFor('1')?.quantity).toBe('3');
      expect(inputOf(fixture).getAttribute('inputmode')).toBe('numeric');
      expect(inputOf(fixture).getAttribute('step')).toBe('1');
      expect(inputOf(fixture).getAttribute('min')).toBe('0');
    });
  }

  it('accepts the exact maximum and rejects a value above it', () => {
    const fixture = createComponent(product('1', 'KG'));
    enterValue(fixture, '999999999');
    expect(cart.lineFor('1')?.quantity).toBe('999999999');

    enterValue(fixture, '1000000000');
    expect(cart.lineFor('1')?.quantity).toBe('999999999');
    expect(fixture.nativeElement.textContent).toContain('Quantité invalide.');
  });

  it('keeps an empty draft without emitting and restores the committed quantity on blur', () => {
    const source = product('1');
    cart.setQuantity(source, '2');
    const fixture = createComponent(source);
    const emitted: string[] = [];
    fixture.componentInstance.quantityChange.subscribe((quantity) => emitted.push(quantity));

    focus(fixture);
    enterValue(fixture, '');
    expect(emitted).toEqual([]);
    expect(cart.lineFor('1')?.quantity).toBe('2');
    expect(inputOf(fixture).value).toBe('');
    expect(fixture.nativeElement.textContent).not.toContain('Quantité minimale : 1.');

    blur(fixture);
    expect(inputOf(fixture).value).toBe('2');
  });

  for (const zero of ['0', '00', '000']) {
    it(`removes on the valid zero ${zero}`, () => {
      const source = product('1');
      cart.setQuantity(source, '2');
      const fixture = createComponent(source);
      const emitted: string[] = [];
      fixture.componentInstance.quantityChange.subscribe((quantity) => emitted.push(quantity));
      enterValue(fixture, zero);
      expect(emitted).toEqual(['0']);
      expect(cart.lineFor('1')).toBeNull();
    });
  }

  it('normalizes leading-zero zero to 0 on blur', () => {
    const source = product('1');
    cart.setQuantity(source, '2');
    const fixture = createComponent(source);
    focus(fixture);
    enterValue(fixture, '000');

    expect(inputOf(fixture).value).toBe('000');
    expect(cart.lineFor('1')).toBeNull();
    blur(fixture);
    expect(inputOf(fixture).value).toBe('0');
  });

  for (const invalid of [
    'abc',
    '3a',
    'a3',
    '+3',
    '-1',
    '-3',
    '1e2',
    '1E2',
    ' 3',
    '3 ',
    '3 4',
    '   ',
  ]) {
    it(`rejects ${invalid} without changing the committed quantity`, () => {
      const source = product('1');
      cart.setQuantity(source, '2');
      const fixture = createComponent(source);
      enterValue(fixture, invalid);

      expect(cart.lineFor('1')?.quantity).toBe('2');
      expect(fixture.nativeElement.textContent).toContain('Quantité invalide.');
      blur(fixture);
      expect(inputOf(fixture).value).toBe('2');
      expect(inputOf(fixture).hasAttribute('aria-invalid')).toBeFalse();
    });
  }

  for (const invalid of ['0.0', '0.000', '0.5', '1.5', '2.25']) {
    it(`rejects fractional quantity ${invalid} for KG`, () => {
      const source = product('1', 'KG');
      cart.setQuantity(source, '2');
      const fixture = createComponent(source);
      enterValue(fixture, invalid);
      expect(cart.lineFor('1')?.quantity).toBe('2');
      expect(fixture.nativeElement.textContent).toContain('Quantité entière requise.');
    });
  }

  it('uses only an input and accepts representative integer quantities', () => {
    const fixture = createComponent(product('1'));
    expect(fixture.nativeElement.querySelectorAll('button').length).toBe(0);
    for (const quantity of ['1', '2', '10']) {
      enterValue(fixture, quantity);
      expect(cart.lineFor('1')?.quantity).toBe(quantity);
    }
  });

  it('keeps an active line at a minimum of one', () => {
    const source = product('1');
    cart.setQuantity(source, '1');
    const fixture = createComponent(source, false);
    expect(inputOf(fixture).getAttribute('min')).toBe('1');
    enterValue(fixture, '0');
    expect(cart.lineFor('1')?.quantity).toBe('1');
    expect(fixture.nativeElement.textContent).toContain('Quantité minimale : 1.');
  });

  it('keeps leading zeros while editing and shows the canonical integer on blur', () => {
    const source = product('1');
    const fixture = createComponent(source);
    focus(fixture);
    enterValue(fixture, '0003');

    expect(inputOf(fixture).value).toBe('0003');
    expect(cart.lineFor('1')?.quantity).toBe('3');
    blur(fixture);
    expect(inputOf(fixture).value).toBe('3');
  });

  it('disables an unavailable product and exposes its state accessibly', () => {
    const fixture = createComponent(product('1', 'KG', false));
    const input = inputOf(fixture);
    expect(input.disabled).toBeTrue();
    expect(input.getAttribute('aria-label')).toBe('Quantité pour Produit 1');
    expect(fixture.nativeElement.textContent).toContain('Produit indisponible');
    expect(cart.isEmpty()).toBeTrue();
  });

  it('associates a visible validation error with the input', () => {
    const fixture = createComponent(product('1'));
    enterValue(fixture, 'invalid');
    const input = inputOf(fixture);
    const error = fixture.nativeElement.querySelector('[role="alert"]') as HTMLElement;
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(input.getAttribute('aria-describedby')).toBe(error.id);
    expect(error.textContent).toContain('Quantité invalide.');
  });

  it('updates accessible and validation text when the locale changes', async () => {
    const fixture = createComponent(product('1'));
    await TestBed.inject(LocaleService).setLanguage('en');
    fixture.detectChanges();
    expect(inputOf(fixture).getAttribute('aria-label')).toBe('Quantity for Produit 1');

    enterValue(fixture, 'invalid');
    expect(fixture.nativeElement.textContent).toContain('Invalid quantity.');
  });

  it('follows external CartState changes while it is not being edited', () => {
    const source = product('1');
    const fixture = createComponent(source);
    cart.setQuantity(source, '4');
    fixture.componentRef.setInput('quantity', '4');
    fixture.detectChanges();
    expect(inputOf(fixture).value).toBe('4');

    cart.remove('1');
    fixture.componentRef.setInput('quantity', '0');
    fixture.detectChanges();
    expect(inputOf(fixture).value).toBe('0');
  });

  it('does not overwrite a draft during editing and adopts the external value on blur', () => {
    const source = product('1');
    cart.setQuantity(source, '2');
    const fixture = createComponent(source);
    focus(fixture);
    enterValue(fixture, '3.5');

    cart.setQuantity(source, '7');
    fixture.componentRef.setInput('quantity', '7');
    fixture.detectChanges();
    expect(inputOf(fixture).value).toBe('3.5');

    blur(fixture);
    expect(inputOf(fixture).value).toBe('7');
  });

  function createComponent(source: CatalogProduct, allowZero = true): ComponentFixture<QuantityInput> {
    const fixture = TestBed.createComponent(QuantityInput);
    fixture.componentRef.setInput('target', {
      id: source.id,
      name: source.name,
      unit: source.unit,
      enabled: source.available,
    });
    fixture.componentRef.setInput('quantity', cart.lineFor(source.id)?.quantity ?? '0');
    fixture.componentRef.setInput('allowZero', allowZero);
    fixture.componentInstance.quantityChange.subscribe((quantity) => {
      cart.setQuantity(source, quantity);
      fixture.componentRef.setInput('quantity', cart.lineFor(source.id)?.quantity ?? '0');
    });
    fixture.detectChanges();
    return fixture;
  }
});

function inputOf(fixture: ComponentFixture<QuantityInput>): HTMLInputElement {
  return fixture.nativeElement.querySelector('input') as HTMLInputElement;
}

function enterValue(fixture: ComponentFixture<QuantityInput>, value: string): void {
  const input = inputOf(fixture);
  input.value = value;
  input.dispatchEvent(new Event('input'));
  fixture.detectChanges();
}

function focus(fixture: ComponentFixture<QuantityInput>): void {
  inputOf(fixture).dispatchEvent(new Event('focus'));
  fixture.detectChanges();
}

function blur(fixture: ComponentFixture<QuantityInput>): void {
  inputOf(fixture).dispatchEvent(new Event('blur'));
  fixture.detectChanges();
}

function product(id: string, unit: CatalogProductUnit = 'KG', available = true): CatalogProduct {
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
      isPromotional: true,
    },
    unit,
    unitQuantity: null,
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: unit === 'KG' ? '1.000' : null,
    origin: null,
    available,
    imageUrl: `/catalog/products/${id}/image`,
    hasImage: false,
  };
}
