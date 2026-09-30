export const SUPPORTED_LANGUAGES = ['fr', 'de', 'it', 'en'] as const;

export type SupportedLanguage = (typeof SUPPORTED_LANGUAGES)[number];

export type SwissLocale = 'fr-CH' | 'de-CH' | 'it-CH' | 'en-CH';

export const DEFAULT_LANGUAGE: SupportedLanguage = 'fr';
export const FALLBACK_LANGUAGE: SupportedLanguage = 'fr';

const SWISS_LOCALES: Record<SupportedLanguage, SwissLocale> = {
  fr: 'fr-CH',
  de: 'de-CH',
  it: 'it-CH',
  en: 'en-CH',
};

export function isSupportedLanguage(value: unknown): value is SupportedLanguage {
  return typeof value === 'string' && SUPPORTED_LANGUAGES.includes(value as SupportedLanguage);
}

export function supportedLanguageOrFallback(value: unknown): SupportedLanguage {
  return isSupportedLanguage(value) ? value : FALLBACK_LANGUAGE;
}

export function swissLocaleFor(language: SupportedLanguage): SwissLocale {
  return SWISS_LOCALES[language];
}
