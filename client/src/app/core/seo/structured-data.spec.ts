import { SUPPORTED_LANGUAGES, swissLocaleFor } from '../i18n/supported-languages';
import { SEO_ORIGIN, seoEntry } from './seo-registry';
import {
  FoodShopStructuredData,
  serializeStructuredData,
  structuredDataFor,
} from './structured-data';

describe('FoodShop structured data', () => {
  const forbiddenProperties = [
    'logo',
    'address',
    'telephone',
    'email',
    'sameAs',
    'taxID',
    'vatID',
    'areaServed',
    'openingHours',
    'legalName',
    'foundingDate',
    'paymentAccepted',
    'shippingDetails',
    'returnPolicy',
    'ContactPoint',
    'Product',
    'Offer',
    'AggregateRating',
    'Review',
    'FAQPage',
    'GroceryStore',
    'LocalBusiness',
  ];

  for (const language of SUPPORTED_LANGUAGES) {
    it(`builds the minimal ${language} Home graph from the SEO registry`, () => {
      const entry = seoEntry('home', language);
      const data = structuredDataFor(entry);

      expect(data).toEqual({
        '@context': 'https://schema.org',
        '@graph': [
          {
            '@type': 'WebPage',
            '@id': `${entry.canonical}#webpage`,
            url: entry.canonical,
            name: entry.title,
            description: entry.description,
            inLanguage: swissLocaleFor(language),
            isPartOf: { '@id': `${SEO_ORIGIN}/#website` },
            about: { '@id': `${SEO_ORIGIN}/#organization` },
          },
          {
            '@type': 'WebSite',
            '@id': `${SEO_ORIGIN}/#website`,
            name: 'FoodShop',
            url: `${SEO_ORIGIN}/`,
            inLanguage: SUPPORTED_LANGUAGES.map(swissLocaleFor),
            publisher: { '@id': `${SEO_ORIGIN}/#organization` },
          },
          {
            '@type': 'OnlineStore',
            '@id': `${SEO_ORIGIN}/#organization`,
            name: 'FoodShop',
            url: `${SEO_ORIGIN}/`,
          },
        ],
      });
      expectValidAndMinimal(data);
    });

    it(`builds the minimal ${language} Contact page from the SEO registry`, () => {
      const entry = seoEntry('contact', language);
      const data = structuredDataFor(entry);

      expect(data).toEqual({
        '@context': 'https://schema.org',
        '@type': 'ContactPage',
        '@id': `${entry.canonical}#webpage`,
        url: entry.canonical,
        name: entry.title,
        description: entry.description,
        inLanguage: swissLocaleFor(language),
        isPartOf: { '@id': `${SEO_ORIGIN}/#website` },
        about: { '@id': `${SEO_ORIGIN}/#organization` },
      });
      expectValidAndMinimal(data);
    });
  }

  it('serializes deterministically and prevents script termination', () => {
    const data = structuredDataFor(seoEntry('home', 'fr'));
    const first = serializeStructuredData(data);
    const second = serializeStructuredData(data);
    expect(second).toBe(first);

    const dangerous = {
      ...structuredDataFor(seoEntry('contact', 'en')),
      description: '</script><script>alert("x")</script>&\u2028\u2029',
    } as FoodShopStructuredData;
    const serialized = serializeStructuredData(dangerous);

    expect(serialized).not.toContain('<');
    expect(serialized).not.toContain('>');
    expect(serialized).not.toContain('&');
    expect(serialized).not.toContain('\u2028');
    expect(serialized).not.toContain('\u2029');
    expect(JSON.parse(serialized).description).toBe(
      '</script><script>alert("x")</script>&\u2028\u2029',
    );
  });

  function expectValidAndMinimal(data: FoodShopStructuredData): void {
    const json = serializeStructuredData(data);
    expect(JSON.parse(json)).toEqual(data);
    expect(json).not.toMatch(/""/);
    for (const forbidden of forbiddenProperties) {
      expect(json).not.toContain(`"${forbidden}"`);
    }
  }
});
