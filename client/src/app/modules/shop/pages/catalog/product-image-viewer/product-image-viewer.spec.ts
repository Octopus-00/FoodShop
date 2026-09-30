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
  const imageDataUrl =
    'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==';

  it('renders the product context and closes from the visible button', async () => {
    const close = jasmine.createSpy('close');
    TestBed.configureTestingModule({
      imports: [ProductImageViewer],
      providers: [
        ...catalogI18nProviders(),
        {
          provide: DIALOG_DATA,
          useValue: {
            imageUrl: imageDataUrl,
            productName: 'Ail AGLIONE',
          } satisfies ProductImageViewerData,
        },
        { provide: DialogRef, useValue: { close } },
      ],
    });
    await TestBed.inject(LocaleService).setLanguage('fr');
    const fixture = TestBed.createComponent(ProductImageViewer);
    fixture.detectChanges();
    const element: HTMLElement = fixture.nativeElement;
    const image = element.querySelector('img') as HTMLImageElement;
    const button = element.querySelector('button') as HTMLButtonElement;

    expect(element.querySelector('h2')?.textContent).toBe('Ail AGLIONE');
    expect(image.getAttribute('src')).toBe(imageDataUrl);
    expect(image.getAttribute('alt')).toBe('Image de Ail AGLIONE');
    expect(button.getAttribute('aria-label')).toBe('Fermer l’image');
    button.click();
    expect(close).toHaveBeenCalledTimes(1);
  });

  it('replaces a broken large image with a neutral error and stays closable', async () => {
    TestBed.configureTestingModule({
      imports: [ProductImageViewer],
      providers: [
        ...catalogI18nProviders(),
        {
          provide: DIALOG_DATA,
          useValue: {
            imageUrl: imageDataUrl,
            productName: 'Produit cassé',
          } satisfies ProductImageViewerData,
        },
        { provide: DialogRef, useValue: { close: jasmine.createSpy('close') } },
      ],
    });
    await TestBed.inject(LocaleService).setLanguage('fr');
    const fixture = TestBed.createComponent(ProductImageViewer);
    fixture.detectChanges();

    (fixture.nativeElement.querySelector('img') as HTMLImageElement).dispatchEvent(
      new Event('error'),
    );
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('img')).toBeNull();
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Impossible de charger l’image.',
    );
    expect(fixture.nativeElement.querySelector('button')).toBeTruthy();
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
        imageUrl: 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==',
        productName: 'Tomates',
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
