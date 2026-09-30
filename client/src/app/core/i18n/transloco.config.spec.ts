import { TestBed } from '@angular/core/testing';
import {
  provideTransloco,
  TRANSLOCO_CONFIG,
  TranslocoConfig,
  TranslocoService,
} from '@jsverse/transloco';

import { foodshopTranslocoConfig } from './transloco.config';
import { FoodShopTranslocoLoader } from './transloco-loader';

describe('FoodShop Transloco configuration', () => {
  it('registers the four languages with French as default and fallback', () => {
    TestBed.configureTestingModule({
      providers: [
        provideTransloco({
          config: foodshopTranslocoConfig(),
          loader: FoodShopTranslocoLoader,
        }),
      ],
    });

    const config = TestBed.inject<TranslocoConfig>(TRANSLOCO_CONFIG);
    const service = TestBed.inject(TranslocoService);
    expect(config.availableLangs).toEqual(['fr', 'de', 'it', 'en']);
    expect(config.defaultLang).toBe('fr');
    expect(config.fallbackLang).toBe('fr');
    expect(config.reRenderOnLangChange).toBeTrue();
    expect(config.missingHandler.useFallbackTranslation).toBeTrue();
    expect(config.prodMode).toBe(!ngDevMode);
    expect(service.getActiveLang()).toBe('fr');
  });
});
