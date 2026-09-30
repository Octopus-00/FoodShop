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
