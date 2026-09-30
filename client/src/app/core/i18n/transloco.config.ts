import { isDevMode } from '@angular/core';
import { translocoConfig, TranslocoConfig } from '@jsverse/transloco';

import {
  DEFAULT_LANGUAGE,
  FALLBACK_LANGUAGE,
  SUPPORTED_LANGUAGES,
} from './supported-languages';

export function foodshopTranslocoConfig(): TranslocoConfig {
  return translocoConfig({
    availableLangs: [...SUPPORTED_LANGUAGES],
    defaultLang: DEFAULT_LANGUAGE,
    fallbackLang: FALLBACK_LANGUAGE,
    reRenderOnLangChange: true,
    prodMode: !isDevMode(),
    missingHandler: {
      useFallbackTranslation: true,
    },
  });
}
