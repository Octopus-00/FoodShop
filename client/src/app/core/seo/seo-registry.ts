import {
  SUPPORTED_LANGUAGES,
  SupportedLanguage,
  SwissLocale,
  swissLocaleFor,
} from '../i18n/supported-languages';
import { LocalizedPublicPage, localizedPublicUrl } from '../i18n/localized-public-routing';

export const SEO_ORIGIN = 'https://zozan-shop.ch';
export const INDEXABLE_ROBOTS = 'index,follow';
export const NON_INDEXABLE_ROBOTS = 'noindex,nofollow';
export const SEO_FALLBACK_TITLE = 'FoodShop';

export type SeoPageKey = LocalizedPublicPage;
export type SeoAlternateLanguage = SwissLocale | 'x-default';

export interface SeoAlternate {
  readonly hreflang: SeoAlternateLanguage;
  readonly href: string;
}

export interface SeoEntry {
  readonly page: SeoPageKey;
  readonly language: SupportedLanguage;
  readonly title: string;
  readonly description: string;
  readonly canonical: string;
  readonly alternates: readonly SeoAlternate[];
  readonly robots: typeof INDEXABLE_ROBOTS;
}

interface SeoCopy {
  readonly title: string;
  readonly description: string;
}

const SEO_COPY: Record<SeoPageKey, Record<SupportedLanguage, SeoCopy>> = {
  home: {
    fr: {
      title: 'FoodShop | Votre épicerie en ligne',
      description:
        'Découvrez le catalogue FoodShop, ajoutez vos produits au panier et commandez en ligne depuis votre espace, pour particuliers et entreprises.',
    },
    de: {
      title: 'FoodShop | Ihr Lebensmittelgeschäft online',
      description:
        'Entdecken Sie den FoodShop-Katalog, legen Sie Ihre Produkte in den Warenkorb und bestellen Sie online über Ihr Konto – für Privatpersonen und Unternehmen.',
    },
    it: {
      title: 'FoodShop | Il vostro negozio di alimentari online',
      description:
        'Scoprite il catalogo FoodShop, aggiungete i prodotti al carrello e ordinate online dal vostro account, per privati e aziende.',
    },
    en: {
      title: 'FoodShop | Your grocery store online',
      description:
        'Explore the FoodShop catalog, add products to your cart and order online from your account, for individuals and companies.',
    },
  },
  contact: {
    fr: {
      title: 'Contactez FoodShop | Aide et renseignements',
      description:
        'Une question sur FoodShop ? Utilisez le formulaire de contact pour nous écrire.',
    },
    de: {
      title: 'FoodShop kontaktieren | Hilfe und Auskunft',
      description:
        'Haben Sie eine Frage zu FoodShop? Schreiben Sie uns über das Kontaktformular.',
    },
    it: {
      title: 'Contattate FoodShop | Assistenza e informazioni',
      description:
        'Avete una domanda su FoodShop? Scriveteci tramite il modulo di contatto.',
    },
    en: {
      title: 'Contact FoodShop | Help and information',
      description:
        'Have a question about FoodShop? Send us a message using the contact form.',
    },
  },
};

function canonicalUrl(language: SupportedLanguage, page: SeoPageKey): string {
  return `${SEO_ORIGIN}${localizedPublicUrl(language, page)}`;
}

function alternatesFor(page: SeoPageKey): readonly SeoAlternate[] {
  return [
    ...SUPPORTED_LANGUAGES.map((language) => ({
      hreflang: swissLocaleFor(language),
      href: canonicalUrl(language, page),
    })),
    { hreflang: 'x-default' as const, href: canonicalUrl('fr', page) },
  ];
}

function createEntry(page: SeoPageKey, language: SupportedLanguage): SeoEntry {
  return {
    page,
    language,
    ...SEO_COPY[page][language],
    canonical: canonicalUrl(language, page),
    alternates: alternatesFor(page),
    robots: INDEXABLE_ROBOTS,
  };
}

export const SEO_REGISTRY: Readonly<Record<SeoPageKey, Readonly<Record<SupportedLanguage, SeoEntry>>>> = {
  home: {
    fr: createEntry('home', 'fr'),
    de: createEntry('home', 'de'),
    it: createEntry('home', 'it'),
    en: createEntry('home', 'en'),
  },
  contact: {
    fr: createEntry('contact', 'fr'),
    de: createEntry('contact', 'de'),
    it: createEntry('contact', 'it'),
    en: createEntry('contact', 'en'),
  },
};

export function seoEntry(page: SeoPageKey, language: SupportedLanguage): SeoEntry {
  return SEO_REGISTRY[page][language];
}
