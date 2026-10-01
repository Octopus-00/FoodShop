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
  },
};

const languages = Object.keys(seo);
const expectedRoutes = languages.flatMap((language) => [
  `/${language}`,
  `/${language}/contact`,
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

function links(html, rel) {
  return tags(html, 'link').filter((tag) => attribute(tag, 'rel') === rel);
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
assert(readFileSync(join(browserRoot, 'index.csr.html'), 'utf8').includes('<app-root'), 'missing CSR shell');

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

console.log(`Validated ${expectedRoutes.length} prerendered routes, robots.txt, sitemap.xml and the CSR shell.`);
