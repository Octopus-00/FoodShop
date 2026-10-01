import { SUPPORTED_LANGUAGES, SupportedLanguage } from '../i18n/supported-languages';

import { SEO_ORIGIN, SeoEntry } from './seo-registry';

export const OPEN_GRAPH_IMAGE_PATH = '/assets/seo/foodshop-social-1200x630.png';
export const OPEN_GRAPH_IMAGE_URL = `${SEO_ORIGIN}${OPEN_GRAPH_IMAGE_PATH}`;
export const OPEN_GRAPH_IMAGE_WIDTH = 1200;
export const OPEN_GRAPH_IMAGE_HEIGHT = 630;
export const OPEN_GRAPH_IMAGE_TYPE = 'image/png';
export const OPEN_GRAPH_SITE_NAME = 'FoodShop';
export const OPEN_GRAPH_TYPE = 'website';

export type OpenGraphLocale = 'fr_CH' | 'de_CH' | 'it_CH' | 'en_CH';

export interface OpenGraphMetadata {
  readonly title: string;
  readonly description: string;
  readonly url: string;
  readonly type: typeof OPEN_GRAPH_TYPE;
  readonly siteName: typeof OPEN_GRAPH_SITE_NAME;
  readonly locale: OpenGraphLocale;
  readonly localeAlternates: readonly OpenGraphLocale[];
  readonly image: string;
  readonly imageWidth: typeof OPEN_GRAPH_IMAGE_WIDTH;
  readonly imageHeight: typeof OPEN_GRAPH_IMAGE_HEIGHT;
  readonly imageType: typeof OPEN_GRAPH_IMAGE_TYPE;
  readonly imageAlt: string;
}

const OPEN_GRAPH_LOCALES: Readonly<Record<SupportedLanguage, OpenGraphLocale>> = {
  fr: 'fr_CH',
  de: 'de_CH',
  it: 'it_CH',
  en: 'en_CH',
};

const OPEN_GRAPH_IMAGE_ALT: Readonly<Record<SupportedLanguage, string>> = {
  fr: 'FoodShop avec une sélection de produits alimentaires devant le lac et les montagnes',
  de: 'FoodShop mit einer Auswahl an Lebensmitteln vor einer See- und Berglandschaft',
  it: 'FoodShop con una selezione di prodotti alimentari davanti al lago e alle montagne',
  en: 'FoodShop with a selection of food products in front of a lake and mountain landscape',
};

export function openGraphFor(entry: SeoEntry): OpenGraphMetadata {
  return {
    title: entry.title,
    description: entry.description,
    url: entry.canonical,
    type: OPEN_GRAPH_TYPE,
    siteName: OPEN_GRAPH_SITE_NAME,
    locale: OPEN_GRAPH_LOCALES[entry.language],
    localeAlternates: SUPPORTED_LANGUAGES.filter(
      (language) => language !== entry.language,
    ).map((language) => OPEN_GRAPH_LOCALES[language]),
    image: OPEN_GRAPH_IMAGE_URL,
    imageWidth: OPEN_GRAPH_IMAGE_WIDTH,
    imageHeight: OPEN_GRAPH_IMAGE_HEIGHT,
    imageType: OPEN_GRAPH_IMAGE_TYPE,
    imageAlt: OPEN_GRAPH_IMAGE_ALT[entry.language],
  };
}
