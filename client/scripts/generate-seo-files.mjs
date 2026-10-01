import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

function decodeHtml(value) {
  return value
    .replaceAll('&amp;', '&')
    .replaceAll('&quot;', '"')
    .replaceAll('&#39;', "'")
    .replaceAll('&#x27;', "'")
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>');
}

function attribute(tag, name) {
  const match = tag.match(new RegExp(`\\s${name}=(?:"([^"]*)"|'([^']*)')`, 'i'));
  return decodeHtml(match?.[1] ?? match?.[2] ?? '');
}

function linkTags(html, rel) {
  return (html.match(/<link\b[^>]*>/gi) ?? []).filter((tag) => attribute(tag, 'rel') === rel);
}

function routeFile(browserRoot, route) {
  return join(browserRoot, ...route.split('/').filter(Boolean), 'index.html');
}

/** Read canonical and alternate URLs that Angular serialized from the central SEO registry. */
export function collectPrerenderSeo(outputRoot) {
  const browserRoot = join(outputRoot, 'browser');
  const manifest = JSON.parse(readFileSync(join(outputRoot, 'prerendered-routes.json'), 'utf8'));
  const routes = Object.keys(manifest.routes ?? {});
  if (routes.length === 0) throw new Error('No prerendered route found');

  const pages = routes.map((route) => {
    const html = readFileSync(routeFile(browserRoot, route), 'utf8');
    const canonicals = linkTags(html, 'canonical');
    if (canonicals.length !== 1) {
      throw new Error(`${route}: expected exactly one canonical link`);
    }
    const alternates = linkTags(html, 'alternate').map((tag) => ({
      hreflang: attribute(tag, 'hreflang'),
      href: attribute(tag, 'href'),
    }));
    if (alternates.length === 0 || alternates.some(({ hreflang, href }) => !hreflang || !href)) {
      throw new Error(`${route}: incomplete alternate links`);
    }
    return { route, canonical: attribute(canonicals[0], 'href'), alternates };
  });

  // Keep each page family together and reuse the alternate order emitted by SEO_REGISTRY.
  return pages.sort((left, right) => {
    const pageOrder = Number(left.route.endsWith('/contact')) - Number(right.route.endsWith('/contact'));
    if (pageOrder !== 0) return pageOrder;
    const languageOrder = (page) => page.alternates.findIndex(({ href }) => href === page.canonical);
    return languageOrder(left) - languageOrder(right);
  });
}

function escapeXml(value) {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&apos;');
}

export function renderRobots(origin) {
  return `User-agent: *\nDisallow: /api/\n\nSitemap: ${origin}/sitemap.xml\n`;
}

export function renderSitemap(pages) {
  const urls = pages
    .map(({ canonical, alternates }) => {
      const links = alternates
        .map(
          ({ hreflang, href }) =>
            `    <xhtml:link rel="alternate" hreflang="${escapeXml(hreflang)}" href="${escapeXml(href)}"/>`,
        )
        .join('\n');
      return `  <url>\n    <loc>${escapeXml(canonical)}</loc>\n${links}\n  </url>`;
    })
    .join('\n');
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${urls}\n</urlset>\n`;
}

export function generateSeoFiles(outputRoot) {
  const pages = collectPrerenderSeo(outputRoot);
  const origins = new Set(pages.map(({ canonical }) => new URL(canonical).origin));
  if (origins.size !== 1) throw new Error('Prerendered canonicals do not share one origin');
  const browserRoot = join(outputRoot, 'browser');
  writeFileSync(join(browserRoot, 'robots.txt'), renderRobots([...origins][0]), 'utf8');
  writeFileSync(join(browserRoot, 'sitemap.xml'), renderSitemap(pages), 'utf8');
}

const invokedPath = process.argv[1] === undefined ? '' : pathToFileURL(process.argv[1]).href;
if (import.meta.url === invokedPath) {
  generateSeoFiles(join(process.cwd(), 'dist', 'foodshop-client'));
  console.log('Generated robots.txt and sitemap.xml from prerendered SEO metadata.');
}
