import { SUPPORTED_LANGUAGES, swissLocaleFor } from '../i18n/supported-languages';
import { INDEXABLE_ROBOTS, SEO_ORIGIN, SeoPageKey, seoEntry } from './seo-registry';

describe('SEO registry', () => {
  const expected = {
    home: {
      fr: {
        title: 'FoodShop | Votre épicerie en ligne',
        description:
          'Découvrez le catalogue FoodShop, ajoutez vos produits au panier et commandez en ligne depuis votre espace, pour particuliers et entreprises.',
        canonical: 'https://zozan-shop.ch/fr/',
      },
      de: {
        title: 'FoodShop | Ihr Lebensmittelgeschäft online',
        description:
          'Entdecken Sie den FoodShop-Katalog, legen Sie Ihre Produkte in den Warenkorb und bestellen Sie online über Ihr Konto – für Privatpersonen und Unternehmen.',
        canonical: 'https://zozan-shop.ch/de/',
      },
      it: {
        title: 'FoodShop | Il vostro negozio di alimentari online',
        description:
          'Scoprite il catalogo FoodShop, aggiungete i prodotti al carrello e ordinate online dal vostro account, per privati e aziende.',
        canonical: 'https://zozan-shop.ch/it/',
      },
      en: {
        title: 'FoodShop | Your grocery store online',
        description:
          'Explore the FoodShop catalog, add products to your cart and order online from your account, for individuals and companies.',
        canonical: 'https://zozan-shop.ch/en/',
      },
    },
    contact: {
      fr: {
        title: 'Contactez FoodShop | Aide et renseignements',
        description:
          'Une question sur FoodShop ? Utilisez le formulaire de contact pour nous écrire.',
        canonical: 'https://zozan-shop.ch/fr/contact',
      },
      de: {
        title: 'FoodShop kontaktieren | Hilfe und Auskunft',
        description:
          'Haben Sie eine Frage zu FoodShop? Schreiben Sie uns über das Kontaktformular.',
        canonical: 'https://zozan-shop.ch/de/contact',
      },
      it: {
        title: 'Contattate FoodShop | Assistenza e informazioni',
        description:
          'Avete una domanda su FoodShop? Scriveteci tramite il modulo di contatto.',
        canonical: 'https://zozan-shop.ch/it/contact',
      },
      en: {
        title: 'Contact FoodShop | Help and information',
        description:
          'Have a question about FoodShop? Send us a message using the contact form.',
        canonical: 'https://zozan-shop.ch/en/contact',
      },
    },
  } as const;

  for (const page of ['home', 'contact'] as const) {
    for (const language of SUPPORTED_LANGUAGES) {
      it(`defines the exact ${language} ${page} metadata`, () => {
        const entry = seoEntry(page, language);

        expect(entry.page).toBe(page);
        expect(entry.language).toBe(language);
        expect(entry.title).toBe(expected[page][language].title);
        expect(entry.description).toBe(expected[page][language].description);
        expect(entry.canonical).toBe(expected[page][language].canonical);
        expect(entry.robots).toBe(INDEXABLE_ROBOTS);
        expect(entry.alternates).toEqual([
          ...SUPPORTED_LANGUAGES.map((alternateLanguage) => ({
            hreflang: swissLocaleFor(alternateLanguage),
            href: canonicalFor(page, alternateLanguage),
          })),
          { hreflang: 'x-default', href: canonicalFor(page, 'fr') },
        ]);

        for (const url of [entry.canonical, ...entry.alternates.map(({ href }) => href)]) {
          expect(url.startsWith(SEO_ORIGIN)).toBeTrue();
          expect(url).not.toContain('www.');
          expect(url).not.toContain('localhost');
          expect(url).not.toContain('?');
          expect(url).not.toContain('#');
        }
      });
    }
  }
});

function canonicalFor(page: SeoPageKey, language: string): string {
  return `${SEO_ORIGIN}/${language}/${page === 'contact' ? 'contact' : ''}`;
}
