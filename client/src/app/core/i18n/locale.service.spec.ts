import { DOCUMENT } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { TranslocoService, Translation } from '@jsverse/transloco';
import { firstValueFrom, Observable, of, Subject, throwError } from 'rxjs';

import { AuthApiService } from '../auth/auth-api.service';
import { AuthSessionCoordinator } from '../auth/auth-session-coordinator';
import {
  LOCALE_LOCAL_STORAGE,
  LOCALE_NAVIGATOR,
  LOCALE_STORAGE_KEY,
  LocaleNavigator,
  LocaleService,
  languageFromBrowserTag,
} from './locale.service';
import { SupportedLanguage } from './supported-languages';

describe('LocaleService', () => {
  let storage: MemoryStorage;
  let browser: MutableLocaleNavigator;
  let transloco: jasmine.SpyObj<TranslocoService>;
  let service: LocaleService;
  let document: Document;

  beforeEach(() => {
    storage = new MemoryStorage();
    browser = { languages: [], language: '' };
    transloco = jasmine.createSpyObj<TranslocoService>('TranslocoService', [
      'load',
      'setActiveLang',
    ]);
    transloco.load.and.callFake(() => of({ common: {} }));
    TestBed.configureTestingModule({
      providers: [
        { provide: LOCALE_LOCAL_STORAGE, useValue: storage },
        { provide: LOCALE_NAVIGATOR, useValue: browser },
        { provide: TranslocoService, useValue: transloco },
      ],
    });
    document = TestBed.inject(DOCUMENT);
    service = TestBed.inject(LocaleService);
  });

  afterEach(() => {
    document.documentElement.lang = 'fr';
  });

  it('accepts valid persisted preferences with priority over the browser', async () => {
    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      storage.setItem(LOCALE_STORAGE_KEY, language);
      browser.languages = ['en-US'];
      await recreateAndInitialize();

      expect(service.activeLanguage()).toBe(language);
      expect(transloco.setActiveLang).toHaveBeenCalledWith(language);
    }
  });

  it('resolves regional browser tags and respects navigator.languages order', async () => {
    const cases: readonly [readonly string[], string, SupportedLanguage][] = [
      [['fr-CH'], '', 'fr'],
      [['de-DE'], '', 'de'],
      [['it-IT'], '', 'it'],
      [['en-US'], '', 'en'],
      [['es-ES', 'IT-ch', 'de-DE'], 'en-US', 'it'],
      [['tr-TR'], 'DE-ch', 'de'],
    ];
    for (const [languages, fallbackLanguage, expected] of cases) {
      browser.languages = languages;
      browser.language = fallbackLanguage;
      await recreateAndInitialize();

      expect(service.activeLanguage()).toBe(expected);
    }
  });

  it('ignores invalid and unsupported browser values and falls back to French', async () => {
    browser.languages = ['es-ES', 'tr-TR', '', 'de garbage'];
    browser.language = 'pt-BR';

    await service.initialize();

    expect(service.activeLanguage()).toBe('fr');
    expect(service.activeLocale()).toBe('fr-CH');
  });

  it('removes an invalid stored preference before resolving the browser', async () => {
    storage.setItem(LOCALE_STORAGE_KEY, 'de-CH');
    browser.languages = ['en-GB'];

    await service.initialize();

    expect(storage.getItem(LOCALE_STORAGE_KEY)).toBeNull();
    expect(service.activeLanguage()).toBe('en');
  });

  it('persists only the short language and restores it in a new service instance', async () => {
    await service.setLanguage('de');

    expect(storage.getItem(LOCALE_STORAGE_KEY)).toBe('de');
    await recreateAndInitialize();
    expect(service.activeLanguage()).toBe('de');
  });

  it('updates Transloco, readonly signals and html lang for all supported languages', async () => {
    const expectedLocales = ['fr-CH', 'de-CH', 'it-CH', 'en-CH'];
    for (const [index, language] of (['fr', 'de', 'it', 'en'] as const).entries()) {
      await service.setLanguage(language);

      expect(service.activeLanguage()).toBe(language);
      expect(service.activeLocale()).toBe(expectedLocales[index]);
      expect(document.documentElement.lang).toBe(expectedLocales[index]);
      expect(transloco.setActiveLang).toHaveBeenCalledWith(language);
    }
  });

  it('rejects an unsupported runtime value without changing or persisting it', async () => {
    await service.setLanguage('de');
    transloco.setActiveLang.calls.reset();

    await expectAsync(service.setLanguage('es' as SupportedLanguage)).toBeRejectedWithError(
      TypeError,
      'Unsupported FoodShop language: es',
    );

    expect(service.activeLanguage()).toBe('de');
    expect(storage.getItem(LOCALE_STORAGE_KEY)).toBe('de');
    expect(transloco.setActiveLang).not.toHaveBeenCalled();
  });

  it('continues without storage when localStorage throws', async () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: LOCALE_LOCAL_STORAGE, useValue: new ThrowingStorage() },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['it-CH'], language: 'it-CH' } },
        { provide: TranslocoService, useValue: transloco },
      ],
    });
    document = TestBed.inject(DOCUMENT);
    service = TestBed.inject(LocaleService);

    await expectAsync(service.initialize()).toBeResolved();
    await expectAsync(service.setLanguage('en')).toBeResolved();
    expect(service.activeLanguage()).toBe('en');
    expect(document.documentElement.lang).toBe('en-CH');
  });

  it('falls back safely to French when a requested dictionary fails to load', async () => {
    transloco.load.and.callFake((language: string): Observable<Translation> =>
      language === 'de' ? throwError(() => new Error('chunk unavailable')) : of({ common: {} }),
    );

    await service.setLanguage('de');

    expect(transloco.load.calls.allArgs().map(([language]) => language)).toEqual(['de', 'fr']);
    expect(service.activeLanguage()).toBe('fr');
    expect(document.documentElement.lang).toBe('fr-CH');
    expect(storage.getItem(LOCALE_STORAGE_KEY)).toBe('fr');
  });

  it('keeps the most recent language during rapid asynchronous changes', async () => {
    const german = new Subject<Translation>();
    const italian = new Subject<Translation>();
    transloco.load.and.callFake((language: string) =>
      language === 'de' ? german : language === 'it' ? italian : of({ common: {} }),
    );

    const germanChange = service.setLanguage('de');
    const italianChange = service.setLanguage('it');
    italian.next({ common: {} });
    italian.complete();
    await italianChange;
    german.next({ common: {} });
    german.complete();
    await germanChange;

    expect(service.activeLanguage()).toBe('it');
    expect(storage.getItem(LOCALE_STORAGE_KEY)).toBe('it');
    expect(transloco.setActiveLang).toHaveBeenCalledTimes(1);
    expect(transloco.setActiveLang).toHaveBeenCalledWith('it');
  });

  it('does not expose storage operations to logout and preserves the preference', async () => {
    TestBed.resetTestingModule();
    const authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['logout']);
    authApi.logout.and.returnValue(of(undefined));
    TestBed.configureTestingModule({
      providers: [
        { provide: LOCALE_LOCAL_STORAGE, useValue: storage },
        { provide: LOCALE_NAVIGATOR, useValue: browser },
        { provide: TranslocoService, useValue: transloco },
        { provide: AuthApiService, useValue: authApi },
      ],
    });
    document = TestBed.inject(DOCUMENT);
    service = TestBed.inject(LocaleService);
    await service.setLanguage('en');

    await firstValueFrom(TestBed.inject(AuthSessionCoordinator).logout());

    expect(storage.getItem(LOCALE_STORAGE_KEY)).toBe('en');
  });

  async function recreateAndInitialize(): Promise<void> {
    TestBed.resetTestingModule();
    transloco.load.calls.reset();
    transloco.setActiveLang.calls.reset();
    transloco.load.and.callFake(() => of({ common: {} }));
    TestBed.configureTestingModule({
      providers: [
        { provide: LOCALE_LOCAL_STORAGE, useValue: storage },
        { provide: LOCALE_NAVIGATOR, useValue: browser },
        { provide: TranslocoService, useValue: transloco },
      ],
    });
    document = TestBed.inject(DOCUMENT);
    service = TestBed.inject(LocaleService);
    await service.initialize();
  }
});

describe('languageFromBrowserTag', () => {
  it('normalizes supported base and regional languages case-insensitively', () => {
    for (const [tag, expected] of [
      ['fr', 'fr'],
      ['fr-FR', 'fr'],
      ['de-CH', 'de'],
      ['de-DE', 'de'],
      ['it-CH', 'it'],
      ['it-IT', 'it'],
      ['en-CH', 'en'],
      ['en-GB', 'en'],
      ['EN-us', 'en'],
    ] as const) {
      expect(languageFromBrowserTag(tag)).toBe(expected);
    }
  });

  it('rejects unsupported or malformed language tags', () => {
    for (const value of ['es-ES', 'tr-TR', '', 'de garbage', null, 42]) {
      expect(languageFromBrowserTag(value)).toBeNull();
    }
  });
});

interface MutableLocaleNavigator extends LocaleNavigator {
  languages: readonly string[];
  language: string;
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

class ThrowingStorage implements Storage {
  get length(): number {
    throw new DOMException('unavailable', 'SecurityError');
  }

  clear(): void {
    throw new DOMException('unavailable', 'SecurityError');
  }

  getItem(): string | null {
    throw new DOMException('unavailable', 'SecurityError');
  }

  key(): string | null {
    throw new DOMException('unavailable', 'SecurityError');
  }

  removeItem(): void {
    throw new DOMException('unavailable', 'SecurityError');
  }

  setItem(): void {
    throw new DOMException('unavailable', 'SecurityError');
  }
}
