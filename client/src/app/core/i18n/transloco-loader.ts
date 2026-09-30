import { Injectable } from '@angular/core';
import { Translation, TranslocoLoader } from '@jsverse/transloco';

import { isSupportedLanguage, SupportedLanguage } from './supported-languages';

type TranslationImport = () => Promise<Translation>;

const TRANSLATION_IMPORTS: Record<SupportedLanguage, TranslationImport> = {
  fr: () => import('./translations/fr').then(({ translation }) => translation),
  de: () => import('./translations/de').then(({ translation }) => translation),
  it: () => import('./translations/it').then(({ translation }) => translation),
  en: () => import('./translations/en').then(({ translation }) => translation),
};

@Injectable()
export class FoodShopTranslocoLoader implements TranslocoLoader {
  getTranslation(language: string): Promise<Translation> {
    if (!isSupportedLanguage(language)) {
      return Promise.reject(new TypeError(`Unsupported FoodShop language: ${language}`));
    }
    return TRANSLATION_IMPORTS[language]();
  }
}
