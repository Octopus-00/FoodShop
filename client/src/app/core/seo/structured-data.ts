import { SUPPORTED_LANGUAGES, swissLocaleFor } from '../i18n/supported-languages';
import { SEO_ORIGIN, SeoEntry } from './seo-registry';

export const FOODSHOP_STRUCTURED_DATA_ATTRIBUTE = 'data-foodshop-structured-data';
export const FOODSHOP_STRUCTURED_DATA_SELECTOR =
  `script[type="application/ld+json"][${FOODSHOP_STRUCTURED_DATA_ATTRIBUTE}]`;

const SCHEMA_CONTEXT = 'https://schema.org';
const WEBSITE_ID = `${SEO_ORIGIN}/#website`;
const ORGANIZATION_ID = `${SEO_ORIGIN}/#organization`;
const WEBSITE_LANGUAGES = SUPPORTED_LANGUAGES.map(swissLocaleFor);

interface EntityReference {
  readonly '@id': string;
}

interface OnlineStoreNode {
  readonly '@type': 'OnlineStore';
  readonly '@id': string;
  readonly name: 'FoodShop';
  readonly url: string;
}

interface WebSiteNode {
  readonly '@type': 'WebSite';
  readonly '@id': string;
  readonly name: 'FoodShop';
  readonly url: string;
  readonly inLanguage: readonly string[];
  readonly publisher: EntityReference;
}

interface PageNode {
  readonly '@type': 'WebPage' | 'ContactPage';
  readonly '@id': string;
  readonly url: string;
  readonly name: string;
  readonly description: string;
  readonly inLanguage: string;
  readonly isPartOf: EntityReference;
  readonly about: EntityReference;
}

export interface HomeStructuredData {
  readonly '@context': typeof SCHEMA_CONTEXT;
  readonly '@graph': readonly [PageNode, WebSiteNode, OnlineStoreNode];
}

export interface ContactStructuredData extends PageNode {
  readonly '@context': typeof SCHEMA_CONTEXT;
  readonly '@type': 'ContactPage';
}

export type FoodShopStructuredData = HomeStructuredData | ContactStructuredData;

export function structuredDataFor(entry: SeoEntry): FoodShopStructuredData {
  const page = pageNode(entry, entry.page === 'home' ? 'WebPage' : 'ContactPage');
  if (entry.page === 'contact') {
    return { '@context': SCHEMA_CONTEXT, ...page, '@type': 'ContactPage' };
  }

  return {
    '@context': SCHEMA_CONTEXT,
    '@graph': [page, websiteNode(), onlineStoreNode()],
  };
}

export function serializeStructuredData(data: FoodShopStructuredData): string {
  return JSON.stringify(data)
    .replaceAll('<', '\\u003C')
    .replaceAll('>', '\\u003E')
    .replaceAll('&', '\\u0026')
    .replaceAll('\u2028', '\\u2028')
    .replaceAll('\u2029', '\\u2029');
}

function pageNode(entry: SeoEntry, type: PageNode['@type']): PageNode {
  return {
    '@type': type,
    '@id': `${entry.canonical}#webpage`,
    url: entry.canonical,
    name: entry.title,
    description: entry.description,
    inLanguage: swissLocaleFor(entry.language),
    isPartOf: { '@id': WEBSITE_ID },
    about: { '@id': ORGANIZATION_ID },
  };
}

function websiteNode(): WebSiteNode {
  return {
    '@type': 'WebSite',
    '@id': WEBSITE_ID,
    name: 'FoodShop',
    url: `${SEO_ORIGIN}/`,
    inLanguage: WEBSITE_LANGUAGES,
    publisher: { '@id': ORGANIZATION_ID },
  };
}

function onlineStoreNode(): OnlineStoreNode {
  return {
    '@type': 'OnlineStore',
    '@id': ORGANIZATION_ID,
    name: 'FoodShop',
    url: `${SEO_ORIGIN}/`,
  };
}
