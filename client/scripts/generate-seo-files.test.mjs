import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  readFrenchNotFound,
  renderRobots,
  renderSitemap,
  renderStaticNotFound,
} from './generate-seo-files.mjs';

const origin = 'https://zozan-shop.ch';
const languages = [
  ['fr-CH', 'fr'],
  ['de-CH', 'de'],
  ['it-CH', 'it'],
  ['en-CH', 'en'],
];
const pages = ['home', 'contact'].flatMap((page) =>
  languages.map(([, language]) => ({
    canonical: `${origin}/${language}/${page === 'contact' ? 'contact' : ''}`,
    alternates: [
      ...languages.map(([hreflang, alternate]) => ({
        hreflang,
        href: `${origin}/${alternate}/${page === 'contact' ? 'contact' : ''}`,
      })),
      { hreflang: 'x-default', href: `${origin}/fr/${page === 'contact' ? 'contact' : ''}` },
    ],
  })),
);

test('renders the exact robots policy with a final newline', () => {
  const robots = renderRobots(origin);
  assert.equal(
    robots,
    'User-agent: *\nDisallow: /api/\n\nSitemap: https://zozan-shop.ch/sitemap.xml\n',
  );
  assert.doesNotMatch(robots, /localhost|www\.|\/(?:shop|admin|login)\//);
  assert.ok(robots.endsWith('\n'));
});

test('renders eight canonical URLs with five reciprocal alternates each', () => {
  const sitemap = renderSitemap(pages);
  const urlBlocks = [...sitemap.matchAll(/<url>\n([\s\S]*?)\n  <\/url>/g)].map((match) => match[1]);
  assert.equal(urlBlocks.length, 8);
  assert.equal((sitemap.match(/<xhtml:link /g) ?? []).length, 40);
  for (const [index, page] of pages.entries()) {
    const block = urlBlocks[index];
    assert.match(block, new RegExp(`<loc>${page.canonical}</loc>`));
    const links = [...block.matchAll(/hreflang="([^"]+)" href="([^"]+)"/g)].map(
      ([, hreflang, href]) => ({ hreflang, href }),
    );
    assert.deepEqual(links, page.alternates);
  }
  const indexedUrls = [
    ...(sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)),
    ...(sitemap.matchAll(/\shref="([^"]+)"/g)),
  ].map((match) => match[1]);
  for (const url of indexedUrls) {
    assert.doesNotMatch(url, /localhost|www\.|\/(?:login|shop|admin)(?:\/|$)|[?#]/);
  }
  assert.ok(sitemap.endsWith('</urlset>\n'));
});

test('escapes XML values', () => {
  const sitemap = renderSitemap([
    {
      canonical: 'https://example.test/a?x=1&y=2',
      alternates: [{ hreflang: 'x-default', href: 'https://example.test/a?x="1"&y=2' }],
    },
  ]);
  assert.match(sitemap, /x=1&amp;y=2/);
  assert.match(sitemap, /x=&quot;1&quot;&amp;y=2/);
});

test('reads the static 404 content from the Angular French dictionary', () => {
  const content = readFrenchNotFound(`export const translation = {
    notFound: {
      title: 'Page introuvable',
      message: 'La page n’existe plus.',
      back: 'Retour à l’accueil',
    },
  };`);
  assert.deepEqual(content, {
    title: 'Page introuvable',
    message: 'La page n’existe plus.',
    back: 'Retour à l’accueil',
  });
});

test('renders a complete standalone 404 page from the Angular sources', () => {
  const html = renderStaticNotFound(
    `<section><p>404</p><h1 #heading tabindex="-1">{{ 'notFound.title' | transloco }}</h1>
    <p>{{ 'notFound.message' | transloco }}</p>
    <a mat-flat-button [routerLink]="homeDestination()">{{ 'notFound.back' | transloco }}</a></section>`,
    ':host { display: block; }',
    {
      title: 'Page <introuvable>',
      message: 'Message & aide',
      back: 'Retour à l’accueil',
    },
  );
  assert.match(html, /^<!doctype html>/);
  assert.match(html, /<html lang="fr-CH">/);
  assert.match(html, /<title>Page &lt;introuvable&gt; \| FoodShop<\/title>/);
  assert.match(html, /<meta name="robots" content="noindex,nofollow">/);
  assert.match(html, /<a href="\/fr\/" aria-label="FoodShop, accueil">FoodShop<\/a>/);
  assert.match(html, /<a href="\/fr\/">Retour à l’accueil<\/a>/);
  assert.match(html, /body \{ display: block; \}/);
  assert.doesNotMatch(html, /\{\{|routerLink|mat-flat-button|#heading|canonical|alternate|ld\+json/i);
});
