import {
  DEFAULT_LANGUAGE,
  FALLBACK_LANGUAGE,
  isSupportedLanguage,
  SUPPORTED_LANGUAGES,
  supportedLanguageOrFallback,
  swissLocaleFor,
} from './supported-languages';

describe('supported languages', () => {
  it('defines exactly the four FoodShop languages in their expected order', () => {
    expect(SUPPORTED_LANGUAGES).toEqual(['fr', 'de', 'it', 'en']);
    expect(DEFAULT_LANGUAGE).toBe('fr');
    expect(FALLBACK_LANGUAGE).toBe('fr');
  });

  it('maps every language to its Swiss locale', () => {
    expect(SUPPORTED_LANGUAGES.map(swissLocaleFor)).toEqual([
      'fr-CH',
      'de-CH',
      'it-CH',
      'en-CH',
    ]);
  });

  it('rejects unknown values and falls back safely to French', () => {
    expect(isSupportedLanguage('fr')).toBeTrue();
    expect(isSupportedLanguage('es')).toBeFalse();
    expect(isSupportedLanguage(null)).toBeFalse();
    expect(supportedLanguageOrFallback('de')).toBe('de');
    expect(supportedLanguageOrFallback('es')).toBe('fr');
    expect(supportedLanguageOrFallback(undefined)).toBe('fr');
  });
});
