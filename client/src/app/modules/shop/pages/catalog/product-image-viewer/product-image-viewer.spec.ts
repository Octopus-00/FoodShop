import { Component, inject } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../../core/i18n/transloco.config';
import {
  ProductImageViewer,
  ProductImageViewerData,
} from './product-image-viewer';

// The overlay fixture models focus trapping, keyboard closure, scroll locking and restoration around a real rendered dialog.
describe('ProductImageViewer', () => {
  const thumbnailUrl = '/catalog/products/1/image/320?v=thumbnail';
  const imageUrl = '/catalog/products/1/image?v=original';

  it('shows the thumbnail immediately and reveals the same original node after load', async () => {
    const close = jasmine.createSpy('close');
    const fixture = await createViewer(
      { productId: '1', name: 'Ail AGLIONE', thumbnailUrl, imageUrl },
      close,
    );
    const element: HTMLElement = fixture.nativeElement;
    const thumbnail = element.querySelector('.thumbnail-image') as HTMLImageElement;
    const beforeOriginal = element.querySelector('.original-image') as HTMLImageElement;
    const button = element.querySelector('button') as HTMLButtonElement;

    expect(element.querySelector('h2')?.textContent).toBe('Ail AGLIONE');
    expect(thumbnail.getAttribute('src')).toBe(thumbnailUrl);
    expect(thumbnail.getAttribute('alt')).toBe('Image de Ail AGLIONE');
    expect(beforeOriginal.getAttribute('src')).toBe(imageUrl);
    expect(beforeOriginal.classList).not.toContain('visible');
    expect(beforeOriginal.getAttribute('aria-hidden')).toBe('true');
    expect(element.querySelectorAll(`img[src="${imageUrl}"]`)).toHaveSize(1);

    beforeOriginal.dispatchEvent(new Event('load'));
    fixture.detectChanges();
    const afterOriginal = element.querySelector('.original-image') as HTMLImageElement;

    expect(afterOriginal).toBe(beforeOriginal);
    expect(afterOriginal.classList).toContain('visible');
    expect(afterOriginal.getAttribute('alt')).toBe('Image de Ail AGLIONE');
    expect(thumbnail.getAttribute('aria-hidden')).toBe('true');
    expect(element.querySelectorAll(`img[src="${imageUrl}"]`)).toHaveSize(1);
    expect(button.getAttribute('aria-label')).toBe('Fermer l’image');
    button.click();
    expect(close).toHaveBeenCalledTimes(1);
  });

  it('keeps the thumbnail and reports a non-blocking original error', async () => {
    const fixture = await createViewer({
      productId: '1',
      name: 'Produit cassé',
      thumbnailUrl,
      imageUrl,
    });
    const thumbnail = fixture.nativeElement.querySelector('.thumbnail-image') as HTMLImageElement;

    (fixture.nativeElement.querySelector('.original-image') as HTMLImageElement).dispatchEvent(
      new Event('error'),
    );
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.thumbnail-image')).toBe(thumbnail);
    expect(thumbnail.getAttribute('src')).toBe(thumbnailUrl);
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Impossible de charger l’image.',
    );
    expect(fixture.nativeElement.querySelector('button')).toBeTruthy();
  });

  it('uses one original image and a neutral error when there is no thumbnail', async () => {
    const fixture = await createViewer({
      productId: '1',
      name: 'Sans miniature',
      thumbnailUrl: null,
      imageUrl,
    });
    const original = fixture.nativeElement.querySelector('.original-image') as HTMLImageElement;

    expect(fixture.nativeElement.querySelector('.thumbnail-image')).toBeNull();
    expect(fixture.nativeElement.querySelectorAll(`img[src="${imageUrl}"]`)).toHaveSize(1);
    original.dispatchEvent(new Event('error'));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Impossible de charger l’image.',
    );
  });

  it('renders a thumbnail alone when the original is absent', async () => {
    const fixture = await createViewer({
      productId: '1',
      name: 'Miniature seule',
      thumbnailUrl,
      imageUrl: null,
    });
    const thumbnail = fixture.nativeElement.querySelector('.thumbnail-image') as HTMLImageElement;

    expect(thumbnail.getAttribute('src')).toBe(thumbnailUrl);
    expect(thumbnail.getAttribute('alt')).toBe('Image de Miniature seule');
    expect(fixture.nativeElement.querySelector('.original-image')).toBeNull();
    expect(fixture.nativeElement.querySelector('[role="status"]')).toBeNull();
  });

  it('renders the neutral error when neither image is available', async () => {
    const fixture = await createViewer({
      productId: '1',
      name: 'Sans image',
      thumbnailUrl: null,
      imageUrl: null,
    });

    expect(fixture.nativeElement.querySelector('img')).toBeNull();
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Impossible de charger l’image.',
    );
  });

  it('does not duplicate a URL shared by the thumbnail and original', async () => {
    const fixture = await createViewer({
      productId: '1',
      name: 'Même URL',
      thumbnailUrl: imageUrl,
      imageUrl,
    });

    expect(fixture.nativeElement.querySelector('.thumbnail-image')).toBeNull();
    expect(fixture.nativeElement.querySelectorAll(`img[src="${imageUrl}"]`)).toHaveSize(1);
  });

  it('ignores callbacks for another product or original URL', async () => {
    const fixture = await createViewer({
      productId: 'current',
      name: 'Courant',
      thumbnailUrl,
      imageUrl,
    });
    const original = fixture.nativeElement.querySelector('.original-image') as HTMLImageElement;

    fixture.componentInstance.markOriginalLoaded('previous', imageUrl);
    fixture.componentInstance.markOriginalError('current', `${imageUrl}-previous`);
    fixture.detectChanges();

    expect(original.classList).not.toContain('visible');
    expect(fixture.nativeElement.querySelector('[role="status"]')).toBeNull();
  });

  it('ignores late events after closing and destroying viewer A before viewer B opens', async () => {
    const viewerA = await createViewer({
      productId: 'a',
      name: 'A',
      thumbnailUrl,
      imageUrl: `${imageUrl}-a`,
    });
    const lateOriginalA = viewerA.nativeElement.querySelector('.original-image') as HTMLImageElement;
    viewerA.destroy();

    TestBed.resetTestingModule();
    const viewerB = await createViewer({
      productId: 'b',
      name: 'B',
      thumbnailUrl,
      imageUrl: `${imageUrl}-b`,
    });
    const originalB = viewerB.nativeElement.querySelector('.original-image') as HTMLImageElement;

    lateOriginalA.dispatchEvent(new Event('load'));
    lateOriginalA.dispatchEvent(new Event('error'));
    viewerB.detectChanges();

    expect(originalB.classList).not.toContain('visible');
    expect(viewerB.nativeElement.querySelector('[role="status"]')).toBeNull();
  });
});

describe('ProductImageViewer CDK dialog behavior', () => {
  let fixture: ComponentFixture<ViewerHost>;

  beforeEach(async () => {
    TestBed.configureTestingModule({ imports: [ViewerHost], providers: catalogI18nProviders() });
    await TestBed.inject(LocaleService).setLanguage('fr');
    fixture = TestBed.createComponent(ViewerHost);
    fixture.detectChanges();
  });

  afterEach(() => {
    TestBed.inject(Dialog).closeAll();
  });

  it('focuses close, traps focus, ignores panel clicks and restores focus after Escape', async () => {
    const trigger = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();

    const pane = document.querySelector('.cdk-overlay-pane') as HTMLElement;
    const close = pane.querySelector('button') as HTMLButtonElement;
    expect(document.activeElement).toBe(close);
    expect(pane.querySelectorAll('.cdk-focus-trap-anchor').length).toBe(2);
    expect(document.documentElement.classList).toContain('cdk-global-scrollblock');

    (pane.querySelector('.viewer-shell') as HTMLElement).click();
    expect(TestBed.inject(Dialog).openDialogs.length).toBe(1);

    document.activeElement?.dispatchEvent(keyboardEvent('Escape', 27));
    await fixture.whenStable();
    expect(TestBed.inject(Dialog).openDialogs.length).toBe(0);
    expect(document.activeElement).toBe(trigger);
    expect(document.documentElement.classList).not.toContain('cdk-global-scrollblock');
  });

  it('closes from the backdrop and returns focus to the trigger', async () => {
    const trigger = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    trigger.focus();
    trigger.click();
    fixture.detectChanges();
    await fixture.whenStable();

    (document.querySelector('.cdk-overlay-backdrop') as HTMLElement).click();
    await fixture.whenStable();
    expect(TestBed.inject(Dialog).openDialogs.length).toBe(0);
    expect(document.activeElement).toBe(trigger);
  });
});

@Component({
  standalone: true,
  template: `<button type="button" (click)="open()">Ouvrir</button>`,
})
class ViewerHost {
  private readonly dialog = inject(Dialog);

  open(): void {
    this.dialog.open<void, ProductImageViewerData, ProductImageViewer>(ProductImageViewer, {
      data: {
        productId: '1',
        name: 'Tomates',
        thumbnailUrl: '/catalog/products/1/image/320?v=thumbnail',
        imageUrl: 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==',
      },
      role: 'dialog',
      ariaModal: true,
      ariaLabelledBy: 'product-image-viewer-title',
      hasBackdrop: true,
      disableClose: false,
      autoFocus: 'first-tabbable',
      restoreFocus: true,
    });
  }
}

async function createViewer(
  data: ProductImageViewerData,
  close = jasmine.createSpy('close'),
): Promise<ComponentFixture<ProductImageViewer>> {
  TestBed.configureTestingModule({
    imports: [ProductImageViewer],
    providers: [
      ...catalogI18nProviders(),
      { provide: DIALOG_DATA, useValue: data },
      { provide: DialogRef, useValue: { close } },
    ],
  });
  await TestBed.inject(LocaleService).setLanguage('fr');
  const fixture = TestBed.createComponent(ProductImageViewer);
  fixture.detectChanges();
  return fixture;
}

function keyboardEvent(key: string, keyCode: number): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, bubbles: true });
  Object.defineProperty(event, 'keyCode', { get: () => keyCode });
  return event;
}

function catalogI18nProviders() {
  return [
    provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
    { provide: LOCALE_LOCAL_STORAGE, useValue: null },
    { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
  ];
}
