import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import ts from 'typescript';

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

function escapeHtml(value) {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

/** Read the French 404 labels from the same dictionary used by the Angular page. */
export function readFrenchNotFound(source) {
  const sourceFile = ts.createSourceFile('fr.ts', source, ts.ScriptTarget.Latest, true);
  let translation;
  const visit = (node) => {
    if (
      ts.isVariableDeclaration(node) &&
      node.name.getText(sourceFile) === 'translation' &&
      node.initializer !== undefined &&
      ts.isObjectLiteralExpression(node.initializer)
    ) {
      translation = node.initializer;
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);

  const property = (object, name) =>
    object.properties.find(
      (entry) =>
        ts.isPropertyAssignment(entry) &&
        (ts.isIdentifier(entry.name) || ts.isStringLiteral(entry.name)) &&
        entry.name.text === name,
    );
  const notFound = translation === undefined ? undefined : property(translation, 'notFound');
  if (notFound === undefined || !ts.isObjectLiteralExpression(notFound.initializer)) {
    throw new Error('French translation dictionary has no notFound object');
  }

  return Object.fromEntries(
    ['title', 'message', 'back'].map((name) => {
      const entry = property(notFound.initializer, name);
      if (
        entry === undefined ||
        (!ts.isStringLiteral(entry.initializer) && !ts.isNoSubstitutionTemplateLiteral(entry.initializer))
      ) {
        throw new Error(`French notFound.${name} must be a static string`);
      }
      return [name, entry.initializer.text];
    }),
  );
}

/** Render a standalone 404 document from the Angular page template, styles and French labels. */
export function renderStaticNotFound(template, componentStyles, content) {
  let page = template
    .replace("{{ 'notFound.title' | transloco }}", escapeHtml(content.title))
    .replace("{{ 'notFound.message' | transloco }}", escapeHtml(content.message))
    .replace("{{ 'notFound.back' | transloco }}", escapeHtml(content.back))
    .replace(/\s+#heading\b/, '')
    .replace(/\s+tabindex="-1"/, '')
    .replace(/\s+mat-flat-button\b/, '')
    .replace(/\s+\[routerLink\]="homeDestination\(\)"/, ' href="/fr/"');
  if (/\{\{|\[routerLink\]|\bmat-flat-button\b|#heading\b/.test(page)) {
    throw new Error('Angular 404 template could not be converted to static HTML');
  }

  const styles = componentStyles.replace(':host', 'body');
  return `<!doctype html>
<html lang="fr-CH">
<head>
  <meta charset="utf-8">
  <title>${escapeHtml(content.title)} | FoodShop</title>
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="robots" content="noindex,nofollow">
  <style>
    html, body { margin: 0; min-height: 100%; }
    body { font-family: Roboto, "Helvetica Neue", sans-serif; background: #f5f5ef; }
    .static-brand { position: absolute; z-index: 1; padding: 1.25rem clamp(1.25rem, 5vw, 4rem); }
    .static-brand a { background: transparent; color: #17231c; font-size: 1.25rem; font-weight: 800; text-decoration: none; }
    .not-found a { display: inline-flex; min-height: 2.75rem; padding: 0 1.5rem; border-radius: 999px; align-items: center; text-decoration: none; }
${styles}
  </style>
</head>
<body>
  <header class="static-brand"><a href="/fr/" aria-label="FoodShop, accueil">FoodShop</a></header>
  <main>
${page.trim()}
  </main>
</body>
</html>
`;
}

function generateStaticNotFound(outputRoot, projectRoot) {
  const pageRoot = join(projectRoot, 'src', 'app', 'core', 'pages', 'not-found');
  const translationSource = readFileSync(
    join(projectRoot, 'src', 'app', 'core', 'i18n', 'translations', 'fr.ts'),
    'utf8',
  );
  const html = renderStaticNotFound(
    readFileSync(join(pageRoot, 'not-found.html'), 'utf8'),
    readFileSync(join(pageRoot, 'not-found.scss'), 'utf8'),
    readFrenchNotFound(translationSource),
  );
  writeFileSync(join(outputRoot, 'browser', '404.html'), html, 'utf8');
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

export function generateSeoFiles(outputRoot, projectRoot = process.cwd()) {
  const pages = collectPrerenderSeo(outputRoot);
  const origins = new Set(pages.map(({ canonical }) => new URL(canonical).origin));
  if (origins.size !== 1) throw new Error('Prerendered canonicals do not share one origin');
  const browserRoot = join(outputRoot, 'browser');
  writeFileSync(join(browserRoot, 'robots.txt'), renderRobots([...origins][0]), 'utf8');
  writeFileSync(join(browserRoot, 'sitemap.xml'), renderSitemap(pages), 'utf8');
  generateStaticNotFound(outputRoot, projectRoot);
}

const invokedPath = process.argv[1] === undefined ? '' : pathToFileURL(process.argv[1]).href;
if (import.meta.url === invokedPath) {
  generateSeoFiles(join(process.cwd(), 'dist', 'foodshop-client'));
  console.log('Generated robots.txt, sitemap.xml and the static 404 page.');
}
