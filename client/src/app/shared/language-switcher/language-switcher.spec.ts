import { DOCUMENT } from '@angular/common';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { TestbedHarnessEnvironment } from '@angular/cdk/testing/testbed';
import { MatMenuHarness } from '@angular/material/menu/testing';
import { provideRouter, Router } from '@angular/router';
import { provideTransloco, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';

import {
  LOCALE_LOCAL_STORAGE,
  LOCALE_NAVIGATOR,
  LOCALE_STORAGE_KEY,
  LocaleService,
} from '../../core/i18n/locale.service';
import { SupportedLanguage } from '../../core/i18n/supported-languages';
import { FoodShopTranslocoLoader } from '../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../core/i18n/transloco.config';
import { LanguageSwitcher } from './language-switcher';

describe('LanguageSwitcher', () => {
  let locale: LocaleServiceStub;

  beforeEach(async () => {
    locale = new LocaleServiceStub();
    await TestBed.configureTestingModule({
      imports: [LanguageSwitcher],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LocaleService, useValue: locale },
      ],
    }).compileComponents();
    const transloco = TestBed.inject(TranslocoService);
    await firstValueFrom(transloco.load('fr'));
    transloco.setActiveLang('fr');
  });

  it('shows the active short language on an accessible menu trigger', () => {
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    const trigger = languageTrigger(fixture.nativeElement);

    expect(trigger.textContent?.replace(/\s/g, '')).toBe('🌐FR▾');
    expect(trigger.getAttribute('aria-label')).toBe('Langue : Français');
    expect(trigger.getAttribute('aria-haspopup')).toBe('menu');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    expect(trigger.type).toBe('button');
    expect(trigger.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
  });

  it('opens a named menu with exactly four full language options', async () => {
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    const menu = await menuHarness(fixture);

    await menu.open();
    const items = await menu.getItems();
    const panel = document.querySelector('[role="menu"]') as HTMLElement;

    expect(await menu.isOpen()).toBeTrue();
    expect(items.length).toBe(4);
    expect(await Promise.all(items.map((item) => item.getText()))).toEqual([
      '✓ Français',
      'Deutsch',
      'Italiano',
      'English',
    ]);
    expect(panel.getAttribute('aria-label')).toBe('Langue');
    expect(
      [...panel.querySelectorAll('[role="menuitemradio"]')].map((item) =>
        item.getAttribute('lang'),
      ),
    ).toEqual(['fr-CH', 'de-CH', 'it-CH', 'en-CH']);
    expect(parseFloat(getComputedStyle(panel).width)).toBeGreaterThanOrEqual(130);
    expect(parseFloat(getComputedStyle(panel).width)).toBeLessThanOrEqual(150);
    for (const item of panel.querySelectorAll<HTMLElement>('[role="menuitemradio"]')) {
      expect(parseFloat(getComputedStyle(item).height)).toBeGreaterThanOrEqual(44);
      expect(item.scrollWidth).toBeLessThanOrEqual(item.clientWidth);
    }
  });

  it('identifies the active option with a visible check and aria-checked', async () => {
    locale.activeLanguageState.set('it');
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    const menu = await menuHarness(fixture);

    expect(languageTrigger(fixture.nativeElement).textContent?.replace(/\s/g, '')).toBe('🌐IT▾');
    await menu.open();
    const selected = document.querySelector('[role="menuitemradio"][aria-checked="true"]');

    expect(selected?.textContent).toContain('✓');
    expect(selected?.textContent).toContain('Italiano');
    expect(document.querySelectorAll('[role="menuitemradio"][aria-checked="true"]')).toHaveSize(1);
  });

  for (const language of ['fr', 'de', 'it', 'en'] as const) {
    it(`selects ${language.toUpperCase()} through LocaleService and closes the menu`, async () => {
      locale.activeLanguageState.set(language === 'fr' ? 'de' : 'fr');
      const fixture = TestBed.createComponent(LanguageSwitcher);
      fixture.detectChanges();
      const menu = await menuHarness(fixture);
      await menu.open();
      const items = await menu.getItems();
      const labels = await Promise.all(items.map((candidate) => candidate.getText()));

      await items[labels.findIndex((label) => label.includes(fullLanguageName(language)))].click();
      await fixture.whenStable();
      fixture.detectChanges();

      expect(locale.setLanguage).toHaveBeenCalledOnceWith(language);
      expect(await menu.isOpen()).toBeFalse();
      expect(languageTrigger(fixture.nativeElement).textContent).toContain(language.toUpperCase());
    });
  }

  it('avoids activating the current language again', async () => {
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    const menu = await menuHarness(fixture);
    await menu.open();

    await (await menu.getItems())[0].click();

    expect(locale.setLanguage).not.toHaveBeenCalled();
    expect(await menu.isOpen()).toBeFalse();
  });

  it('opens from the keyboard and Escape closes the menu while restoring trigger focus', async () => {
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    const trigger = languageTrigger(fixture.nativeElement);
    const menu = await menuHarness(fixture);

    trigger.focus();
    trigger.dispatchEvent(keyboardEvent('Enter', 13));
    trigger.click();
    await fixture.whenStable();
    expect(await menu.isOpen()).toBeTrue();

    document.querySelector('[role="menu"]')?.dispatchEvent(keyboardEvent('Escape', 27));
    await fixture.whenStable();

    expect(await menu.isOpen()).toBeFalse();
    expect(document.activeElement).toBe(trigger);
  });

  it('disables the trigger and exposes a busy state while loading', async () => {
    let finish!: () => void;
    locale.setLanguage.and.callFake(() => new Promise<void>((resolve) => (finish = resolve)));
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();

    const change = fixture.componentInstance.selectLanguage('de');
    fixture.detectChanges();
    const trigger = languageTrigger(fixture.nativeElement);

    expect(trigger.getAttribute('aria-busy')).toBe('true');
    expect(trigger.disabled).toBeTrue();
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Changement de langue',
    );

    locale.activeLanguageState.set('de');
    finish();
    await change;
  });

  it('keeps the active option coherent and announces an activation failure', async () => {
    locale.setLanguage.and.rejectWith(new Error('chunk unavailable'));
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();

    await fixture.componentInstance.selectLanguage('de');
    fixture.detectChanges();

    expect(locale.activeLanguage()).toBe('fr');
    expect(languageTrigger(fixture.nativeElement).textContent).toContain('FR');
    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
      'Impossible de changer la langue',
    );
  });

  it('changes the runtime locale without navigating away from an Auth URL', async () => {
    const router = TestBed.inject(Router);
    spyOnProperty(router, 'url', 'get').and.returnValue('/login');
    const navigate = spyOn(router, 'navigateByUrl');
    const fixture = TestBed.createComponent(LanguageSwitcher);

    await fixture.componentInstance.selectLanguage('de');
    fixture.detectChanges();

    expect(locale.setLanguage).toHaveBeenCalledOnceWith('de');
    expect(navigate).not.toHaveBeenCalled();
    expect(router.url).toBe('/login');
    expect(languageTrigger(fixture.nativeElement).textContent).toContain('DE');
  });
});

describe('LanguageSwitcher with LocaleService', () => {
  it('synchronizes the trigger, localStorage and html lang for all four languages', async () => {
    const storage = new MemoryStorage();
    await TestBed.configureTestingModule({
      imports: [LanguageSwitcher],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: storage },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
      ],
    }).compileComponents();
    const locale = TestBed.inject(LocaleService);
    const document = TestBed.inject(DOCUMENT);
    await locale.initialize();
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();

    for (const [language, htmlLanguage] of [
      ['de', 'de-CH'],
      ['it', 'it-CH'],
      ['en', 'en-CH'],
      ['fr', 'fr-CH'],
    ] as const) {
      await fixture.componentInstance.selectLanguage(language);
      fixture.detectChanges();

      expect(locale.activeLanguage()).toBe(language);
      expect(document.documentElement.lang).toBe(htmlLanguage);
      expect(storage.getItem(LOCALE_STORAGE_KEY)).toBe(language);
      expect(languageTrigger(fixture.nativeElement).textContent).toContain(language.toUpperCase());
    }
    document.documentElement.lang = 'fr';
  });
});

class LocaleServiceStub {
  readonly activeLanguageState = signal<SupportedLanguage>('fr');
  readonly activeLanguage = this.activeLanguageState.asReadonly();
  readonly setLanguage = jasmine.createSpy('setLanguage').and.callFake(
    async (language: SupportedLanguage) => this.activeLanguageState.set(language),
  );
}

function languageTrigger(root: HTMLElement): HTMLButtonElement {
  return root.querySelector('.language-trigger') as HTMLButtonElement;
}

async function menuHarness(fixture: ReturnType<typeof TestBed.createComponent<LanguageSwitcher>>) {
  return TestbedHarnessEnvironment.loader(fixture).getHarness(MatMenuHarness);
}

function fullLanguageName(language: SupportedLanguage): string {
  return { fr: 'Français', de: 'Deutsch', it: 'Italiano', en: 'English' }[language];
}

function keyboardEvent(key: string, keyCode: number): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, bubbles: true });
  Object.defineProperty(event, 'keyCode', { get: () => keyCode });
  return event;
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
