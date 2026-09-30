import { DOCUMENT } from '@angular/common';
import {
  computed,
  inject,
  Injectable,
  InjectionToken,
  signal,
} from '@angular/core';
import { TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';

import {
  DEFAULT_LANGUAGE,
  isSupportedLanguage,
  SupportedLanguage,
  swissLocaleFor,
} from './supported-languages';

export const LOCALE_STORAGE_KEY = 'foodshop.ui-locale.v1';

export const LOCALE_LOCAL_STORAGE = new InjectionToken<Storage | null>('LOCALE_LOCAL_STORAGE', {
  providedIn: 'root',
  factory: () => {
    try {
      return localStorage;
    } catch {
      return null;
    }
  },
});

export interface LocaleNavigator {
  readonly languages: readonly string[];
  readonly language: string;
}

export const LOCALE_NAVIGATOR = new InjectionToken<LocaleNavigator>('LOCALE_NAVIGATOR', {
  providedIn: 'root',
  factory: () => navigator,
});

@Injectable({ providedIn: 'root' })
export class LocaleService {
  private readonly transloco = inject(TranslocoService);
  private readonly storage = inject(LOCALE_LOCAL_STORAGE);
  private readonly browser = inject(LOCALE_NAVIGATOR);
  private readonly document = inject(DOCUMENT);
  private readonly activeLanguageState = signal<SupportedLanguage>(DEFAULT_LANGUAGE);
  private activationSequence = 0;

  readonly activeLanguage = this.activeLanguageState.asReadonly();
  readonly activeLocale = computed(() => swissLocaleFor(this.activeLanguageState()));

  constructor() {
    this.synchronizeDocument(DEFAULT_LANGUAGE);
  }

  initialize(): Promise<void> {
    return this.activate(this.resolveInitialLanguage(), false);
  }

  setLanguage(language: SupportedLanguage): Promise<void> {
    if (!isSupportedLanguage(language)) {
      return Promise.reject(new TypeError(`Unsupported FoodShop language: ${String(language)}`));
    }
    return this.activate(language, true);
  }

  private resolveInitialLanguage(): SupportedLanguage {
    const stored = this.readStoredLanguage();
    if (stored !== null) {
      return stored;
    }

    for (const candidate of this.browserLanguages()) {
      const language = languageFromBrowserTag(candidate);
      if (language !== null) {
        return language;
      }
    }
    return DEFAULT_LANGUAGE;
  }

  private async activate(language: SupportedLanguage, persist: boolean): Promise<void> {
    const sequence = ++this.activationSequence;
    try {
      await firstValueFrom(this.transloco.load(language));
      if (sequence === this.activationSequence) {
        this.applyLanguage(language, persist);
      }
    } catch {
      if (sequence !== this.activationSequence) {
        return;
      }
      await this.activateFallback(sequence, persist);
    }
  }

  private async activateFallback(sequence: number, persist: boolean): Promise<void> {
    try {
      await firstValueFrom(this.transloco.load(DEFAULT_LANGUAGE));
      if (sequence === this.activationSequence) {
        this.applyLanguage(DEFAULT_LANGUAGE, persist);
      }
    } catch {
      // Conserver la dernière langue pleinement chargée évite un état partiellement activé.
    }
  }

  private applyLanguage(language: SupportedLanguage, persist: boolean): void {
    this.transloco.setActiveLang(language);
    this.activeLanguageState.set(language);
    this.synchronizeDocument(language);
    if (persist) {
      this.persistSafely(language);
    }
  }

  private synchronizeDocument(language: SupportedLanguage): void {
    this.document.documentElement.lang = swissLocaleFor(language);
  }

  private readStoredLanguage(): SupportedLanguage | null {
    let stored: string | null;
    try {
      stored = this.storage?.getItem(LOCALE_STORAGE_KEY) ?? null;
    } catch {
      return null;
    }
    if (stored === null) {
      return null;
    }
    if (isSupportedLanguage(stored)) {
      return stored;
    }
    try {
      this.storage?.removeItem(LOCALE_STORAGE_KEY);
    } catch {
      // Une préférence invalide reste ignorée si le navigateur refuse son nettoyage.
    }
    return null;
  }

  private browserLanguages(): readonly string[] {
    try {
      const languages = Array.isArray(this.browser.languages) ? this.browser.languages : [];
      const language = typeof this.browser.language === 'string' ? this.browser.language : '';
      return [...languages, language];
    } catch {
      return [];
    }
  }

  private persistSafely(language: SupportedLanguage): void {
    try {
      this.storage?.setItem(LOCALE_STORAGE_KEY, language);
    } catch {
      // La langue active reste utilisable lorsque localStorage est indisponible ou plein.
    }
  }
}

export function languageFromBrowserTag(value: unknown): SupportedLanguage | null {
  if (typeof value !== 'string') {
    return null;
  }
  const normalized = value.trim().toLowerCase();
  if (!/^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$/.test(normalized)) {
    return null;
  }
  const primaryLanguage = normalized.split('-', 1)[0];
  return isSupportedLanguage(primaryLanguage) ? primaryLanguage : null;
}
