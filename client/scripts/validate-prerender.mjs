import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import {
  collectPrerenderSeo,
  renderRobots,
  renderSitemap,
} from './generate-seo-files.mjs';

const outputRoot = join(process.cwd(), 'dist', 'foodshop-client');
const browserRoot = join(outputRoot, 'browser');
const origin = 'https://zozan-shop.ch';
const openGraphImageUrl = `${origin}/assets/seo/foodshop-social-1200x630.png`;
const openGraphImageFile = join(browserRoot, 'assets', 'seo', 'foodshop-social-1200x630.png');

const seo = {
  fr: {
    locale: 'fr-CH',
    homeTitle: 'FoodShop | Votre épicerie en ligne',
    homeDescription:
      'Découvrez le catalogue FoodShop, ajoutez vos produits au panier et commandez en ligne depuis votre espace, pour particuliers et entreprises.',
    homeHeading: 'Votre épicerie, en ligne.',
    homePrimary: 'Pourquoi FoodShop',
    contactTitle: 'Contactez FoodShop | Aide et renseignements',
    contactDescription:
      'Une question sur FoodShop ? Utilisez le formulaire de contact pour nous écrire.',
    contactHeading: 'Contact',
    contactPrimary: 'Une question sur nos produits ou nos services',
    imageAlt: 'FoodShop avec une sélection de produits alimentaires devant le lac et les montagnes',
  },
  de: {
    locale: 'de-CH',
    homeTitle: 'FoodShop | Ihr Lebensmittelgeschäft online',
    homeDescription:
      'Entdecken Sie den FoodShop-Katalog, legen Sie Ihre Produkte in den Warenkorb und bestellen Sie online über Ihr Konto – für Privatpersonen und Unternehmen.',
    homeHeading: 'Ihr Lebensmittelgeschäft online.',
    homePrimary: 'Warum FoodShop?',
    contactTitle: 'FoodShop kontaktieren | Hilfe und Auskunft',
    contactDescription:
      'Haben Sie eine Frage zu FoodShop? Schreiben Sie uns über das Kontaktformular.',
    contactHeading: 'Kontakt',
    contactPrimary: 'Haben Sie eine Frage zu unseren Produkten oder Dienstleistungen',
    imageAlt: 'FoodShop mit einer Auswahl an Lebensmitteln vor einer See- und Berglandschaft',
  },
  it: {
    locale: 'it-CH',
    homeTitle: 'FoodShop | Il vostro negozio di alimentari online',
    homeDescription:
      'Scoprite il catalogo FoodShop, aggiungete i prodotti al carrello e ordinate online dal vostro account, per privati e aziende.',
    homeHeading: 'Il vostro negozio di alimentari online.',
    homePrimary: 'Perché FoodShop?',
    contactTitle: 'Contattate FoodShop | Assistenza e informazioni',
    contactDescription:
      'Avete una domanda su FoodShop? Scriveteci tramite il modulo di contatto.',
    contactHeading: 'Contatti',
    contactPrimary: 'Avete una domanda sui nostri prodotti o servizi',
    imageAlt: 'FoodShop con una selezione di prodotti alimentari davanti al lago e alle montagne',
  },
  en: {
    locale: 'en-CH',
    homeTitle: 'FoodShop | Your grocery store online',
    homeDescription:
      'Explore the FoodShop catalog, add products to your cart and order online from your account, for individuals and companies.',
    homeHeading: 'Your grocery store online.',
    homePrimary: 'Why FoodShop?',
    contactTitle: 'Contact FoodShop | Help and information',
    contactDescription:
      'Have a question about FoodShop? Send us a message using the contact form.',
    contactHeading: 'Contact',
    contactPrimary: 'Do you have a question about our products or services',
    imageAlt: 'FoodShop with a selection of food products in front of a lake and mountain landscape',
  },
};

const languages = Object.keys(seo);
const expectedRoutes = languages.flatMap((language) => [
  `/${language}`,
  `/${language}/contact`,
]);

const structuredDataForbiddenNames = new Set([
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
]);

function fail(message) {
  throw new Error(`Prerender validation failed: ${message}`);
}

function assert(condition, message) {
  if (!condition) fail(message);
}

function escapeHtml(value) {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;');
}

function decodeHtml(value) {
  return value
    .replaceAll('&nbsp;', ' ')
    .replaceAll('&#160;', ' ')
    .replaceAll('&amp;', '&')
    .replaceAll('&quot;', '"')
    .replaceAll('&#39;', "'")
    .replaceAll('&#x27;', "'")
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>');
}

function visibleText(fragment) {
  return decodeHtml(
    fragment
      .replace(/<!--.*?-->/gs, ' ')
      .replace(/<script\b.*?<\/script>/gis, ' ')
      .replace(/<style\b.*?<\/style>/gis, ' ')
      .replace(/<[^>]+>/g, ' '),
  )
    .replace(/\s+/g, ' ')
    .trim();
}

function attribute(tag, name) {
  const match = tag.match(new RegExp(`\\s${name}=(?:"([^"]*)"|'([^']*)')`, 'i'));
  return decodeHtml(match?.[1] ?? match?.[2] ?? '');
}

function tags(html, tagName) {
  return html.match(new RegExp(`<${tagName}\\b[^>]*>`, 'gi')) ?? [];
}

function metaContent(html, name) {
  const match = tags(html, 'meta').find((tag) => attribute(tag, 'name') === name);
  return match === undefined ? null : attribute(match, 'content');
}

function metasByProperty(html, property) {
  return tags(html, 'meta').filter((tag) => attribute(tag, 'property') === property);
}

function openGraphTags(html) {
  return tags(html, 'meta').filter((tag) => attribute(tag, 'property').startsWith('og:'));
}

function links(html, rel) {
  return tags(html, 'link').filter((tag) => attribute(tag, 'rel') === rel);
}

function foodShopStructuredData(html, route) {
  const scripts = [...html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/gi)].filter(
    ([, attributes]) =>
      /\btype=(?:"application\/ld\+json"|'application\/ld\+json')/i.test(attributes) &&
      /\bdata-foodshop-structured-data(?:\s|=|$)/i.test(attributes),
  );
  assert(scripts.length === 1, `${route}: expected one FoodShop JSON-LD script, got ${scripts.length}`);

  try {
    return JSON.parse(scripts[0][2]);
  } catch (error) {
    fail(`${route}: FoodShop JSON-LD is not parseable (${error.message})`);
  }
}

function assertNoEmptyOrForbiddenStructuredData(value, route, path = '$') {
  if (typeof value === 'string') {
    assert(value.trim() !== '', `${route}: empty structured-data value at ${path}`);
    return;
  }
  if (Array.isArray(value)) {
    assert(value.length > 0, `${route}: empty structured-data array at ${path}`);
    value.forEach((item, index) =>
      assertNoEmptyOrForbiddenStructuredData(item, route, `${path}[${index}]`),
    );
    return;
  }
  if (value !== null && typeof value === 'object') {
    for (const [key, item] of Object.entries(value)) {
      assert(!structuredDataForbiddenNames.has(key), `${route}: forbidden structured-data property ${key}`);
      if (key === '@type') {
        for (const type of Array.isArray(item) ? item : [item]) {
          assert(!structuredDataForbiddenNames.has(type), `${route}: forbidden structured-data type ${type}`);
        }
      }
      assertNoEmptyOrForbiddenStructuredData(item, route, `${path}.${key}`);
    }
  }
}

function assertAbsoluteStructuredDataUrls(value, route) {
  if (Array.isArray(value)) {
    value.forEach((item) => assertAbsoluteStructuredDataUrls(item, route));
    return;
  }
  if (value === null || typeof value !== 'object') return;
  for (const [key, item] of Object.entries(value)) {
    if (key === '@id' || key === 'url') {
      assert(typeof item === 'string' && new URL(item).origin === origin, `${route}: invalid absolute ${key}`);
    }
    assertAbsoluteStructuredDataUrls(item, route);
  }
}

function assertPageNode(node, route, type, canonical, title, description, locale) {
  assert(node['@type'] === type, `${route}: wrong page structured-data type`);
  assert(node['@id'] === `${canonical}#webpage`, `${route}: wrong page structured-data @id`);
  assert(node.url === canonical, `${route}: structured-data URL differs from canonical`);
  assert(node.name === title, `${route}: structured-data name differs from SEO title`);
  assert(node.description === description, `${route}: structured-data description differs from SEO description`);
  assert(node.inLanguage === locale, `${route}: wrong page structured-data language`);
  assert(node.isPartOf?.['@id'] === `${origin}/#website`, `${route}: wrong WebSite reference`);
  assert(node.about?.['@id'] === `${origin}/#organization`, `${route}: wrong OnlineStore reference`);
  assert(
    JSON.stringify(Object.keys(node).sort()) ===
      JSON.stringify(
        [
          ...(Object.hasOwn(node, '@context') ? ['@context'] : []),
          '@type',
          '@id',
          'url',
          'name',
          'description',
          'inLanguage',
          'isPartOf',
          'about',
        ].sort(),
      ),
    `${route}: unexpected ${type} property`,
  );
}

function assertStructuredData(html, route, page, entry, title, description) {
  const data = foodShopStructuredData(html, route);
  assert(data['@context'] === 'https://schema.org', `${route}: wrong structured-data context`);
  assertNoEmptyOrForbiddenStructuredData(data, route);
  assertAbsoluteStructuredDataUrls(data, route);
  const canonical = `${origin}${route}${page === 'home' ? '/' : ''}`;

  if (page === 'contact') {
    assert(!('@graph' in data), `${route}: ContactPage must not duplicate shared entities`);
    assertPageNode(data, route, 'ContactPage', canonical, title, description, entry.locale);
    assert(
      JSON.stringify(Object.keys(data).sort()) ===
        JSON.stringify(
          ['@context', '@type', '@id', 'url', 'name', 'description', 'inLanguage', 'isPartOf', 'about'].sort(),
        ),
      `${route}: unexpected ContactPage property`,
    );
    return;
  }

  assert(Array.isArray(data['@graph']) && data['@graph'].length === 3, `${route}: wrong Home graph size`);
  assert(
    JSON.stringify(Object.keys(data).sort()) === JSON.stringify(['@context', '@graph'].sort()),
    `${route}: unexpected Home graph property`,
  );
  const nodes = new Map(data['@graph'].map((node) => [node['@type'], node]));
  assert(
    JSON.stringify([...nodes.keys()].sort()) ===
      JSON.stringify(['OnlineStore', 'WebPage', 'WebSite'].sort()),
    `${route}: wrong Home graph types`,
  );
  assertPageNode(nodes.get('WebPage'), route, 'WebPage', canonical, title, description, entry.locale);
  assert(
    JSON.stringify(nodes.get('WebSite')) ===
      JSON.stringify({
        '@type': 'WebSite',
        '@id': `${origin}/#website`,
        name: 'FoodShop',
        url: `${origin}/`,
        inLanguage: languages.map((language) => seo[language].locale),
        publisher: { '@id': `${origin}/#organization` },
      }),
    `${route}: WebSite is not minimal or exact`,
  );
  assert(
    JSON.stringify(nodes.get('OnlineStore')) ===
      JSON.stringify({
        '@type': 'OnlineStore',
        '@id': `${origin}/#organization`,
        name: 'FoodShop',
        url: `${origin}/`,
      }),
    `${route}: OnlineStore is not minimal or exact`,
  );
}

function assertCommonHtml(html, route, entry, title, description, heading, primary) {
  const page = route.endsWith('/contact') ? 'contact' : 'home';
  assert(/^<!doctype html>/i.test(html), `${route}: missing complete document`);
  assert(new RegExp(`<html\\b[^>]*lang="${entry.locale}"`, 'i').test(html), `${route}: wrong html lang`);
  const root = html.match(/<app-root\b[^>]*>([\s\S]*?)<\/app-root>/i)?.[1] ?? '';
  assert(visibleText(root).length > 100, `${route}: app-root is empty`);
  assert(html.includes(`<title>${escapeHtml(title)}</title>`), `${route}: wrong title`);
  assert(metaContent(html, 'description') === description, `${route}: wrong description`);
  assert(metaContent(html, 'robots') === 'index,follow', `${route}: wrong robots directive`);
  assertStructuredData(html, route, page, entry, title, description);
  assertOpenGraph(html, route, entry, title, description);

  const canonical = links(html, 'canonical');
  assert(canonical.length === 1, `${route}: expected one canonical, got ${canonical.length}`);
  assert(
    attribute(canonical[0], 'href') === `${origin}${route}${page === 'home' ? '/' : ''}`,
    `${route}: wrong canonical`,
  );

  const alternates = links(html, 'alternate').filter((tag) => attribute(tag, 'hreflang') !== '');
  assert(alternates.length === 5, `${route}: expected five hreflang links`);
  const expectedAlternates = new Map(
    languages.map((language) => [
      seo[language].locale,
      `${origin}/${language}${page === 'contact' ? '/contact' : '/'}`,
    ]),
  );
  expectedAlternates.set('x-default', `${origin}/fr${page === 'contact' ? '/contact' : '/'}`);
  for (const link of alternates) {
    const hreflang = attribute(link, 'hreflang');
    assert(expectedAlternates.get(hreflang) === attribute(link, 'href'), `${route}: wrong ${hreflang} alternate`);
    expectedAlternates.delete(hreflang);
  }
  assert(expectedAlternates.size === 0, `${route}: missing hreflang alternate`);

  const h1 = html.match(/<h1\b[^>]*>([\s\S]*?)<\/h1>/i)?.[1] ?? '';
  assert(visibleText(h1) === heading, `${route}: wrong H1 (${visibleText(h1)})`);
  assert(visibleText(root).includes(primary), `${route}: missing translated primary content`);
  assert(html.includes(`href="/${route.split('/')[1]}`), `${route}: missing localized Home link`);
  assert(html.includes(`href="/${route.split('/')[1]}/contact"`), `${route}: missing localized Contact link`);

  assert(!/(?:home|contact|public)\.[A-Za-z][\w.]*/.test(visibleText(root)), `${route}: raw Transloco key`);
  for (const other of languages.filter((language) => language !== route.split('/')[1])) {
    assert(!html.includes(`<title>${escapeHtml(seo[other].homeTitle)}</title>`), `${route}: foreign Home title`);
    assert(!html.includes(`<title>${escapeHtml(seo[other].contactTitle)}</title>`), `${route}: foreign Contact title`);
    assert(metaContent(html, 'description') !== seo[other].homeDescription, `${route}: foreign Home description`);
    assert(metaContent(html, 'description') !== seo[other].contactDescription, `${route}: foreign Contact description`);
  }

  assert(!/<app-(?:login|catalog|cart|admin|profile|client-order)\b/i.test(html), `${route}: private UI serialized`);
  assert(!/(?:foodshop_session|csrf[_-]?token|captcha_id|captcha_answer|active_company|idempotency-key)/i.test(html), `${route}: sensitive state serialized`);
  assert(!/"(?:user|email|role|customer_type|company_id)"\s*:/i.test(html), `${route}: Auth or Company identity serialized`);
}

function assertOpenGraph(html, route, entry, title, description) {
  const activeLocale = entry.locale.replace('-', '_');
  const expectedSingletons = new Map([
    ['og:title', title],
    ['og:description', description],
    ['og:url', `${origin}${route}${route.endsWith('/contact') ? '' : '/'}`],
    ['og:type', 'website'],
    ['og:site_name', 'FoodShop'],
    ['og:locale', activeLocale],
    ['og:image', openGraphImageUrl],
    ['og:image:width', '1200'],
    ['og:image:height', '630'],
    ['og:image:type', 'image/png'],
    ['og:image:alt', entry.imageAlt],
  ]);
  for (const [property, content] of expectedSingletons) {
    const matching = metasByProperty(html, property);
    assert(matching.length === 1, `${route}: expected one ${property}, got ${matching.length}`);
    assert(attribute(matching[0], 'content') === content, `${route}: wrong ${property}`);
  }

  const alternates = metasByProperty(html, 'og:locale:alternate');
  const expectedAlternates = languages
    .map((language) => seo[language].locale.replace('-', '_'))
    .filter((locale) => locale !== activeLocale);
  assert(alternates.length === 3, `${route}: expected three Open Graph locale alternates`);
  assert(
    JSON.stringify(alternates.map((tag) => attribute(tag, 'content'))) ===
      JSON.stringify(expectedAlternates),
    `${route}: wrong Open Graph locale alternates`,
  );
  assert(openGraphTags(html).length === 14, `${route}: unexpected Open Graph tag count`);
  assert(!/name=(?:"|')twitter:/i.test(html), `${route}: unexpected Twitter metadata`);
}

for (const language of languages) {
  const entry = seo[language];
  for (const page of ['home', 'contact']) {
    const route = `/${language}${page === 'contact' ? '/contact' : ''}`;
    const file = join(browserRoot, language, ...(page === 'contact' ? ['contact'] : []), 'index.html');
    const html = readFileSync(file, 'utf8');
    assertCommonHtml(
      html,
      route,
      entry,
      entry[`${page}Title`],
      entry[`${page}Description`],
      entry[`${page}Heading`],
      entry[`${page}Primary`],
    );

    if (page === 'home') {
      assert(html.includes('class="countdown">--:--:--</strong>'), `${route}: unstable countdown`);
    } else {
      assert(/<form\b[^>]*>[\s\S]*<\/form>/i.test(html), `${route}: contact form missing`);
      assert(html.includes('id="contact-captcha-answer"'), `${route}: CAPTCHA field missing`);
      assert(!/<div\b[^>]*class="captcha-image-frame"/i.test(html), `${route}: real CAPTCHA frame serialized`);
      assert(!/data:image\/png/i.test(html), `${route}: CAPTCHA image serialized`);
      assert(/<button\b[^>]*type="submit"[^>]*disabled/i.test(html), `${route}: submit must be disabled`);
    }
  }
}

const manifest = JSON.parse(readFileSync(join(outputRoot, 'prerendered-routes.json'), 'utf8'));
const actualRoutes = Object.keys(manifest.routes ?? {}).sort();
assert(
  JSON.stringify(actualRoutes) === JSON.stringify([...expectedRoutes].sort()),
  `unexpected prerendered routes: ${actualRoutes.join(', ')}`,
);
const csrShell = readFileSync(join(browserRoot, 'index.csr.html'), 'utf8');
assert(csrShell.includes('<app-root'), 'missing CSR shell');
assert(openGraphTags(csrShell).length === 0, 'CSR shell contains Open Graph metadata');
assert(
  !/<script\b[^>]*\bdata-foodshop-structured-data(?:\s|=|>)/i.test(csrShell),
  'CSR shell contains page-specific FoodShop JSON-LD',
);

const notFoundHtml = readFileSync(join(browserRoot, '404.html'), 'utf8');
assert(/^<!doctype html>/i.test(notFoundHtml), '404.html is not a complete HTML document');
assert(/<html\b[^>]*lang="fr-CH"/i.test(notFoundHtml), '404.html has the wrong language');
assert(/<title>[^<]*404|<title>Page introuvable \| FoodShop<\/title>/i.test(notFoundHtml), '404.html has no suitable title');
assert(metaContent(notFoundHtml, 'robots') === 'noindex,nofollow', '404.html has the wrong robots directive');
assert(visibleText(notFoundHtml).includes('FoodShop'), '404.html does not identify FoodShop');
assert(visibleText(notFoundHtml).includes('404'), '404.html has no visible 404 message');
assert(/<a\b[^>]*href="\/fr\/"/i.test(notFoundHtml), '404.html has no real French Home link');
assert(links(notFoundHtml, 'canonical').length === 0, '404.html contains a canonical link');
assert(links(notFoundHtml, 'alternate').length === 0, '404.html contains alternate links');
assert(!/application\/ld\+json|data-foodshop-structured-data/i.test(notFoundHtml), '404.html contains FoodShop JSON-LD');
assert(!/(?:foodshop_session|csrf[_-]?token|captcha_id|captcha_answer|active_company|idempotency-key)/i.test(notFoundHtml), '404.html contains private or CAPTCHA data');
assert(!/(?:notFound|home|contact|public)\.[A-Za-z][\w.]*/.test(visibleText(notFoundHtml)), '404.html contains a raw Transloco key');
assert(openGraphTags(notFoundHtml).length === 0, '404.html contains Open Graph metadata');

const openGraphImage = readFileSync(openGraphImageFile);
assert(openGraphImage.length > 24, 'Open Graph image is empty');
assert(
  openGraphImage.subarray(0, 8).equals(Buffer.from([137, 80, 78, 71, 13, 10, 26, 10])),
  'Open Graph image is not a PNG',
);
assert(openGraphImage.subarray(12, 16).toString('ascii') === 'IHDR', 'Open Graph image has no IHDR');
assert(openGraphImage.readUInt32BE(16) === 1200, 'Open Graph image width is not 1200');
assert(openGraphImage.readUInt32BE(20) === 630, 'Open Graph image height is not 630');

const prerenderSeo = collectPrerenderSeo(outputRoot);
assert(prerenderSeo.length === expectedRoutes.length, 'SEO file source does not contain eight pages');
const origins = new Set(prerenderSeo.map(({ canonical }) => new URL(canonical).origin));
assert(origins.size === 1 && origins.has(origin), 'SEO files use the wrong canonical origin');
assert(
  readFileSync(join(browserRoot, 'robots.txt'), 'utf8') === renderRobots(origin),
  'robots.txt differs from the canonical SEO origin',
);
assert(
  readFileSync(join(browserRoot, 'sitemap.xml'), 'utf8') === renderSitemap(prerenderSeo),
  'sitemap.xml differs from prerendered canonical/hreflang metadata',
);

console.log(`Validated ${expectedRoutes.length} prerendered routes, Open Graph image, 404.html, robots.txt, sitemap.xml and the CSR shell.`);
