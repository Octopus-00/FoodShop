import { SUPPORTED_LANGUAGES } from '../i18n/supported-languages';

import {
  OPEN_GRAPH_IMAGE_HEIGHT,
  OPEN_GRAPH_IMAGE_TYPE,
  OPEN_GRAPH_IMAGE_URL,
  OPEN_GRAPH_IMAGE_WIDTH,
  OPEN_GRAPH_SITE_NAME,
  OPEN_GRAPH_TYPE,
  openGraphFor,
} from './open-graph';
import { seoEntry } from './seo-registry';

describe('Open Graph metadata', () => {
  const expectedLocales = {
    fr: 'fr_CH',
    de: 'de_CH',
    it: 'it_CH',
    en: 'en_CH',
  } as const;
  const expectedImageAlt = {
    fr: 'FoodShop avec une sélection de produits alimentaires devant le lac et les montagnes',
    de: 'FoodShop mit einer Auswahl an Lebensmitteln vor einer See- und Berglandschaft',
    it: 'FoodShop con una selezione di prodotti alimentari davanti al lago e alle montagne',
    en: 'FoodShop with a selection of food products in front of a lake and mountain landscape',
  } as const;

  for (const page of ['home', 'contact'] as const) {
    for (const language of SUPPORTED_LANGUAGES) {
      it(`derives the complete ${language} ${page} metadata from the SEO entry`, () => {
        const entry = seoEntry(page, language);
        const metadata = openGraphFor(entry);

        expect(metadata).toEqual({
          title: entry.title,
          description: entry.description,
          url: entry.canonical,
          type: OPEN_GRAPH_TYPE,
          siteName: OPEN_GRAPH_SITE_NAME,
          locale: expectedLocales[language],
          localeAlternates: SUPPORTED_LANGUAGES.filter(
            (alternateLanguage) => alternateLanguage !== language,
          ).map((alternateLanguage) => expectedLocales[alternateLanguage]),
          image: OPEN_GRAPH_IMAGE_URL,
          imageWidth: OPEN_GRAPH_IMAGE_WIDTH,
          imageHeight: OPEN_GRAPH_IMAGE_HEIGHT,
          imageType: OPEN_GRAPH_IMAGE_TYPE,
          imageAlt: expectedImageAlt[language],
        });
      });
    }
  }
});
