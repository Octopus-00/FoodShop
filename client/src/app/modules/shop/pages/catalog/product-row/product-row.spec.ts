import { Component } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { provideTransloco } from '@jsverse/transloco';
import { Subject } from 'rxjs';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../../core/i18n/transloco.config';
import { CatalogProduct } from '../../../models/catalog.models';
import { CatalogProductRow } from './product-row';
import { ProductImageViewer } from '../product-image-viewer/product-image-viewer';

// The dialog double and controlled close result verify overlay lifecycle and duplicate-open protection through the rendered row.
describe('CatalogProductRow', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [CatalogProductRow],
      providers: [
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
  });

  it('keeps the component host as the semantic article without a wrapper', () => {
    const fixture = TestBed.createComponent(ProductRowHost);
    fixture.detectChanges();
    const row = fixture.debugElement.query(By.directive(CatalogProductRow)).nativeElement as HTMLElement;

    expect(row.tagName).toBe('ARTICLE');
    expect(row.hasAttribute('appcatalogproductrow')).toBeTrue();
    expect(row.querySelector('article')).toBeNull();
  });

  it('renders the product identity, detail, origin, unit and real QuantityInput', () => {
    const fixture = createRow(product({ unit: 'PIECE' }), '2');
    const element: HTMLElement = fixture.nativeElement;
    const quantity = element.querySelector('.quantity-cell input') as HTMLInputElement;

    expect(element.textContent).toContain('Tomates de test');
    expect(element.textContent).toContain('DEV-TEST-1');
    expect(element.textContent).toContain('Détail test');
    expect(element.textContent).toContain('Suisse');
    expect(element.textContent).toContain('pièce');
    expect(quantity.value).toBe('2');
    expect(quantity.getAttribute('aria-label')).toBe('Quantité pour Tomates de test');
    expect(element.querySelectorAll('button')).toHaveSize(0);
  });

  it('re-emits a valid quantity without owning the cart', () => {
    const fixture = createRow(product(), '0');
    const emitted: string[] = [];
    fixture.componentInstance.quantityChanged.subscribe((quantity) => emitted.push(quantity));
    const input = fixture.nativeElement.querySelector('.quantity-cell input') as HTMLInputElement;

    input.value = '3';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(emitted).toEqual(['3']);
    expect(fixture.componentInstance.quantity()).toBe('0');
  });

  for (const test of [
    { unit: 'PIECE' as const, suffix: '/ pièce', label: 'pièce' },
    { unit: 'COLIS' as const, suffix: '/ colis', label: 'colis' },
    { unit: 'BOUTEILLE' as const, suffix: '/ bouteille', label: 'bouteille' },
    { unit: 'KG' as const, suffix: '/ kg', label: 'kg' },
  ]) {
    it(`renders the PACKAGE_V2 contract for ${test.unit}`, () => {
      const fixture = createRow(product({ unit: test.unit, weightKg: '1.500' }));
      const text = fixture.nativeElement.textContent as string;

      expect(text).toContain(`5.46 CHF ${test.suffix}`);
      expect(text).toContain(test.label);
      expect(
        (fixture.nativeElement.querySelector('.quantity-cell input') as HTMLInputElement).disabled,
      ).toBeFalse();
      if (test.unit === 'KG') {
        expect(text).toContain('1 conditionnement : 1,5 kg');
      } else {
        expect(text).toContain('1,5 kg');
      }
    });
  }

  it('makes a KG product without a valid package weight unavailable', () => {
    const fixture = createRow(product({ unit: 'KG', weightKg: null }));
    const element: HTMLElement = fixture.nativeElement;

    expect(element.classList).toContain('product-unavailable');
    expect(element.querySelector('[role="status"]')?.textContent).toContain('Indisponible');
    expect((element.querySelector('.quantity-cell input') as HTMLInputElement).disabled).toBeTrue();
    expect(element.textContent).toContain('Produit indisponible');
  });

  it('preserves the standard promotion markup and accessible descriptions', () => {
    const fixture = createRow(product({ promotional: true }));
    const element: HTMLElement = fixture.nativeElement;

    expect(element.querySelector('.normal-price')?.textContent).toContain('5.46 CHF / kg');
    expect(element.querySelector('.effective-price')?.textContent).toContain('4.16 CHF / kg');
    expect(element.querySelector('.normal-price del')).toBeNull();
    expect(element.querySelector('.promotion-label')?.textContent).toContain('Promo');
    expect(element.textContent).toContain('Prix normal HT :');
    expect(element.textContent).toContain('Prix promotionnel');
    expect(element.querySelector('.net-price')?.textContent).toContain('HT · TVA 8,1%');
  });

  for (const test of [
    { unit: 'KG' as const, minimum: 3, visible: 'Dès 3 cond.', accessible: '3 conditionnements' },
    { unit: 'PIECE' as const, minimum: 1, visible: 'Dès 1 pièce', accessible: '1 pièce' },
    { unit: 'PIECE' as const, minimum: 3, visible: 'Dès 3 pièces', accessible: '3 pièces' },
    { unit: 'COLIS' as const, minimum: 1, visible: 'Dès 1 colis', accessible: '1 colis' },
    { unit: 'BOUTEILLE' as const, minimum: 1, visible: 'Dès 1 bouteille', accessible: '1 bouteille' },
    { unit: 'BOUTEILLE' as const, minimum: 3, visible: 'Dès 3 bouteilles', accessible: '3 bouteilles' },
  ]) {
    it(`renders the accessible threshold offer for ${test.unit} at ${test.minimum}`, () => {
      const fixture = createRow(
        product({
          unit: test.unit,
          normalNetCents: 3500,
          promotionOffer: {
            minimumQuantity: test.minimum,
            finalNetCents: 3150,
            finalGrossCents: 3405,
          },
        }),
      );
      const offer = fixture.nativeElement.querySelector('.threshold-offer') as HTMLElement;

      expect(offer.textContent).toContain(test.visible);
      expect(offer.querySelector('del')?.textContent).toContain('35.00 CHF');
      expect(offer.querySelector('strong')?.textContent).toContain('31.50 CHF');
      expect(offer.getAttribute('aria-label')).toContain(test.accessible);
      expect(offer.getAttribute('aria-label')).toContain('ancien prix 35.00 CHF');
      expect(offer.getAttribute('aria-label')).toContain('nouveau prix 31.50 CHF');
    });
  }

  it('renders only the effective HT price when there is no promotion', () => {
    const fixture = createRow(product());
    const element: HTMLElement = fixture.nativeElement;

    expect(element.querySelector('.normal-price')).toBeNull();
    expect(element.querySelector('.promotion-label')).toBeNull();
    expect(element.querySelector('.effective-price')?.textContent).toContain('5.46 CHF / kg');
    expect(element.textContent).not.toContain('Prix promotionnel');
  });

  it('keeps the image non-interactive before loading and neutralizes it after an error', () => {
    const fixture = createRow(product());
    const image = fixture.nativeElement.querySelector('img') as HTMLImageElement;
    const placeholder = fixture.nativeElement.querySelector('.product-image') as HTMLElement;

    expect(placeholder.getAttribute('aria-hidden')).toBe('true');
    expect(image.getAttribute('src')).toBe('/catalog/products/1/image/320?v=thumb-1');
    expect(image.getAttribute('alt')).toBe('');
    expect(image.getAttribute('loading')).toBe('lazy');
    expect(image.getAttribute('decoding')).toBe('async');
    expect(image.getAttribute('width')).toBe('56');
    expect(image.getAttribute('height')).toBe('56');
    expect(image.hasAttribute('fetchpriority')).toBeFalse();
    expect(fixture.nativeElement.querySelectorAll('.product-image img').length).toBe(1);
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeNull();
    image.dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('img')).toBe(image);
    expect(fixture.nativeElement.querySelector('.product-image-error')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeNull();
  });

  it('keeps the exact same image node when loading succeeds', () => {
    const fixture = createRow(product());
    const beforeImage = fixture.nativeElement.querySelector('.product-image img') as HTMLImageElement;

    beforeImage.dispatchEvent(new Event('load'));
    fixture.detectChanges();

    const afterImage = fixture.nativeElement.querySelector('.product-image img') as HTMLImageElement;
    expect(afterImage).toBe(beforeImage);
    expect(fixture.nativeElement.querySelectorAll('.product-image img').length).toBe(1);
    expect(fixture.nativeElement.querySelector('.product-image-loaded')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeTruthy();
  });

  it('keeps the official placeholder decorative and non-interactive', () => {
    const fixture = createRow(product({ hasImage: false }));
    const placeholder = fixture.nativeElement.querySelector('.product-image') as HTMLElement;
    const image = placeholder.querySelector('img') as HTMLImageElement;

    expect(placeholder.tagName).toBe('DIV');
    expect(placeholder.getAttribute('aria-hidden')).toBe('true');
    expect(image.getAttribute('alt')).toBe('');
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeNull();
  });

  it('opens one accessible viewer after the real thumbnail loads and resets after close', () => {
    const dialog = TestBed.inject(Dialog);
    const firstClosed = new Subject<void>();
    const secondClosed = new Subject<void>();
    const refs = [
      { closed: firstClosed.asObservable() },
      { closed: secondClosed.asObservable() },
    ] as unknown as DialogRef<unknown, unknown>[];
    const open = spyOn(dialog, 'open').and.returnValues(...refs);
    const fixture = createRow(product({ name: 'Ail AGLIONE' }));
    const thumbnail = fixture.nativeElement.querySelector('img') as HTMLImageElement;

    thumbnail.dispatchEvent(new Event('load'));
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('.product-image-trigger') as HTMLButtonElement;
    const loadedThumbnail = fixture.nativeElement.querySelector('.product-image img') as HTMLImageElement;
    expect(trigger.tagName).toBe('BUTTON');
    expect(trigger.type).toBe('button');
    expect(trigger.getAttribute('aria-label')).toBe('Agrandir l’image de Ail AGLIONE');
    expect(loadedThumbnail).toBe(thumbnail);
    expect(loadedThumbnail.getAttribute('alt')).toBe('');

    trigger.click();
    trigger.click();
    expect(open).toHaveBeenCalledTimes(1);
    expect(open.calls.mostRecent().args[0]).toBe(ProductImageViewer);
    expect(open.calls.mostRecent().args[1]).toEqual(
      jasmine.objectContaining({
        data: {
          productId: '1',
          name: 'Ail AGLIONE',
          thumbnailUrl: '/catalog/products/1/image/320?v=thumb-1',
          imageUrl: '/catalog/products/1/image?v=original-1',
        },
        role: 'dialog',
        ariaModal: true,
        ariaLabelledBy: 'product-image-viewer-title',
        hasBackdrop: true,
        disableClose: false,
        autoFocus: 'first-tabbable',
        restoreFocus: true,
      }),
    );

    firstClosed.next();
    firstClosed.complete();
    trigger.click();
    expect(open).toHaveBeenCalledTimes(2);
  });

  it('falls back to the original for display when the thumbnail URL is null', () => {
    const dialog = TestBed.inject(Dialog);
    const open = spyOn(dialog, 'open').and.returnValue({
      closed: new Subject<void>().asObservable(),
    } as unknown as DialogRef<unknown, unknown>);
    const fixture = createRow(product({ thumbnailUrl: null }));
    const image = fixture.nativeElement.querySelector('img') as HTMLImageElement;

    expect(image.getAttribute('src')).toBe('/catalog/products/1/image?v=original-1');
    image.dispatchEvent(new Event('load'));
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('.product-image-trigger') as HTMLButtonElement).click();

    expect(open).toHaveBeenCalledWith(
      ProductImageViewer,
      jasmine.objectContaining({
        data: {
          productId: '1',
          name: 'Tomates de test',
          thumbnailUrl: null,
          imageUrl: '/catalog/products/1/image?v=original-1',
        },
      }),
    );
  });

  it('does not retain a previous image error when the product input changes', () => {
    const fixture = createRow(product({ id: '1' }));
    (fixture.nativeElement.querySelector('img') as HTMLImageElement).dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.product-image-error')).toBeTruthy();

    fixture.componentRef.setInput('product', product({ id: '2' }));
    fixture.detectChanges();
    expect((fixture.nativeElement.querySelector('img') as HTMLImageElement).src).toContain(
      '/catalog/products/2/image/320?v=thumb-2',
    );
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeNull();
  });

  it('ignores a late image event after the product input changes', () => {
    const fixture = createRow(product({ id: '1' }));
    const previousImage = fixture.nativeElement.querySelector('img') as HTMLImageElement;

    fixture.componentRef.setInput('product', product({ id: '2' }));
    fixture.detectChanges();
    const currentImage = fixture.nativeElement.querySelector('img') as HTMLImageElement;
    expect(currentImage).not.toBe(previousImage);

    previousImage.dispatchEvent(new Event('load'));
    previousImage.dispatchEvent(new Event('error'));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeNull();
    expect(fixture.nativeElement.querySelector('.product-image-error')).toBeNull();

    currentImage.dispatchEvent(new Event('load'));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.product-image-trigger')).toBeTruthy();
  });

  it('uses the current fallback for absent optional product data', () => {
    const fixture = createRow(product({ detail: null, origin: null, weightKg: null, unit: 'PIECE' }));
    const element: HTMLElement = fixture.nativeElement;

    expect(element.querySelector('.detail-cell')?.textContent).toContain('—');
    expect(element.querySelector('.weight-cell')?.textContent).toContain('—');
    expect(element.querySelector('.origin-cell')?.textContent).toContain('—');
    expect(element.textContent).not.toContain('null');
    expect(element.textContent).not.toContain('undefined');
  });

  it('reformats price, quantity and percentage when the active locale changes', async () => {
    const locale = TestBed.inject(LocaleService);
    const fixture = createRow(product({ unit: 'BOUTEILLE', weightKg: '1.500' }));

    expect(fixture.nativeElement.textContent).toContain('5.46 CHF / bouteille');
    expect(fixture.nativeElement.textContent).toContain('1,5 kg');
    expect(fixture.nativeElement.textContent).toContain('8,1%');

    await locale.setLanguage('de');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('CHF 5.46 / Flasche');
    expect(fixture.nativeElement.textContent).toContain('1.5 kg');
    expect(fixture.nativeElement.textContent).toContain('8.1%');
  });

  it('localizes product UI in all languages without translating API catalog data', async () => {
    const locale = TestBed.inject(LocaleService);
    const source = product({
      name: 'FROMAGE DB',
      detail: 'Description DB',
      origin: 'Origine DB',
      available: false,
    });
    const fixture = createRow(source);
    const expectations = {
      fr: ['Indisponible', 'Détail', 'Origine'],
      de: ['Nicht verfügbar', 'Details', 'Herkunft'],
      it: ['Non disponibile', 'Dettaglio', 'Origine'],
      en: ['Unavailable', 'Details', 'Origin'],
    } as const;

    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      await locale.setLanguage(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent as string;
      for (const label of expectations[language]) expect(text).toContain(label);
      expect(text).toContain('FROMAGE DB');
      expect(text).toContain('Description DB');
      expect(text).toContain('Origine DB');
    }
  });

  it('renders a long title without changing or truncating its accessible text', () => {
    const name = 'Ail AGLIONE en très long conditionnement professionnel pour restauration collective';
    const fixture = createRow(product({ name }));

    expect(fixture.nativeElement.querySelector('h3')?.textContent).toBe(name);
  });
});

@Component({
  imports: [CatalogProductRow],
  template: `
    <article appCatalogProductRow [product]="source" quantity="0"></article>
  `,
})
class ProductRowHost {
  readonly source = product();
}

function createRow(
  source: CatalogProduct,
  quantity = '0',
): ComponentFixture<CatalogProductRow> {
  const fixture = TestBed.createComponent(CatalogProductRow);
  fixture.componentRef.setInput('product', source);
  fixture.componentRef.setInput('quantity', quantity);
  fixture.detectChanges();
  return fixture;
}

function product(options: {
  id?: string;
  name?: string;
  unit?: CatalogProduct['unit'];
  available?: boolean;
  promotional?: boolean;
  detail?: string | null;
  origin?: string | null;
  weightKg?: string | null;
  normalNetCents?: number;
  promotionOffer?: CatalogProduct['promotionOffer'];
  hasImage?: boolean;
  thumbnailUrl?: string | null;
} = {}): CatalogProduct {
  const id = options.id ?? '1';
  return {
    id,
    reference: `DEV-TEST-${id}`,
    name: options.name ?? 'Tomates de test',
    detail: options.detail === undefined ? 'Détail test' : options.detail,
    categoryId: '10',
    subcategoryId: '11',
    unit: options.unit ?? 'KG',
    unitQuantity: '1.000',
    unitContentValue: null,
    unitContentUnit: null,
    weightKg: options.weightKg === undefined ? '1.250' : options.weightKg,
    origin: options.origin === undefined ? 'Suisse' : options.origin,
    available: options.available ?? true,
    imageUrl: `/catalog/products/${id}/image?v=original-${id}`,
    thumbnailUrl:
      options.thumbnailUrl === undefined
        ? `/catalog/products/${id}/image/320?v=thumb-${id}`
        : options.thumbnailUrl,
    hasImage: options.hasImage ?? true,
    price: {
      normalNetCents: options.normalNetCents ?? 546,
      effectiveNetCents: options.promotional ? 416 : 546,
      normalGrossCents: 590,
      effectiveGrossCents: options.promotional ? 450 : 590,
      vatRate: '8.10',
      isPromotional: options.promotional ?? false,
    },
    promotionOffer: options.promotionOffer ?? null,
  };
}
