import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';
import { provideTransloco, TranslocoService, Translation } from '@jsverse/transloco';

import { SUPPORTED_LANGUAGES, SupportedLanguage } from './supported-languages';
import { foodshopTranslocoConfig } from './transloco.config';
import { FoodShopTranslocoLoader } from './transloco-loader';

describe('FoodShopTranslocoLoader', () => {
  it('loads a complete minimal dictionary for every supported language', async () => {
    const loader = new FoodShopTranslocoLoader();
    const expected: Record<SupportedLanguage, string> = {
      fr: 'Socle multilingue actif.',
      de: 'Mehrsprachige Grundlage aktiv.',
      it: 'Base multilingue attiva.',
      en: 'Multilingual foundation active.',
    };

    for (const language of SUPPORTED_LANGUAGES) {
      const value = await loader.getTranslation(language);
      expect(readCommonTest(value)).toBe(expected[language]);
      expect(readLanguageKeys(value)).toEqual([
        'changeFailed',
        'changingLabel',
        'de',
        'en',
        'fr',
        'it',
        'selectorLabel',
      ]);
    }
  });

  it('keeps every dictionary structurally identical and every leaf non-empty', async () => {
    const loader = new FoodShopTranslocoLoader();
    const dictionaries = await Promise.all(
      SUPPORTED_LANGUAGES.map(async (language) => [language, await loader.getTranslation(language)] as const),
    );
    const referenceKeys = flattenedKeys(dictionaries[0][1]);

    for (const [language, dictionary] of dictionaries) {
      const keys = flattenedKeys(dictionary);
      expect(keys).withContext(language).toEqual(referenceKeys);
      for (const key of keys) {
        expect(readLeaf(dictionary, key).trim()).withContext(`${language}:${key}`).not.toBe('');
      }
    }
  });

  it('rejects an unsupported language', async () => {
    await expectAsync(new FoodShopTranslocoLoader().getTranslation('es')).toBeRejectedWithError(
      TypeError,
      'Unsupported FoodShop language: es',
    );
  });

  it('loads translations through build imports without making an HTTP or /api request', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideTransloco({
          config: foodshopTranslocoConfig(),
          loader: FoodShopTranslocoLoader,
        }),
      ],
    });
    const service = TestBed.inject(TranslocoService);
    const http = TestBed.inject(HttpTestingController);

    expect(readCommonTest(await firstValueFrom(service.load('fr')))).toBe(
      'Socle multilingue actif.',
    );
    http.expectNone((request) => request.url.startsWith('/api'));
    http.verify();
  });
});

function readCommonTest(value: Translation): string {
  return (value['common'] as Translation)['test'] as string;
}

function readLanguageKeys(value: Translation): string[] {
  const common = value['common'] as Translation;
  return Object.keys(common['language'] as Translation).sort();
}

function flattenedKeys(value: Translation, prefix = ''): string[] {
  return Object.entries(value)
    .flatMap(([key, entry]) => {
      const path = prefix ? `${prefix}.${key}` : key;
      return typeof entry === 'string' ? [path] : flattenedKeys(entry as Translation, path);
    })
    .sort();
}

function readLeaf(value: Translation, path: string): string {
  return path.split('.').reduce<Translation | string>((entry, key) => {
    return (entry as Translation)[key] as Translation | string;
  }, value) as string;
}
