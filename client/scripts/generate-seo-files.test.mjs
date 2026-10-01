import assert from 'node:assert/strict';
import { test } from 'node:test';

import { renderRobots, renderSitemap } from './generate-seo-files.mjs';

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
