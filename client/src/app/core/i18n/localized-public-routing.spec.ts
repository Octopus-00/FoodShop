import { DefaultUrlSerializer, UrlSegment } from '@angular/router';

import {
  localizedPublicCommands,
  localizedPublicLanguageMatcher,
  localizedPublicRouteFromUrlTree,
  localizedPublicUrl,
} from './localized-public-routing';

describe('localized public routing', () => {
  const serializer = new DefaultUrlSerializer();

  it('matches exactly the four supported language roots', () => {
    for (const language of ['fr', 'de', 'it', 'en'] as const) {
      const segment = new UrlSegment(language, {});
      const result = localizedPublicLanguageMatcher([segment], null as never, null as never);

      expect(result?.consumed).toEqual([segment]);
      expect(result?.posParams?.['lang'].path).toBe(language);
    }
  });

  it('consumes the terminal empty segment used by direct Home URLs with a trailing slash', () => {
    const language = new UrlSegment('de', {});
    const trailingSlash = new UrlSegment('', {});

    expect(
      localizedPublicLanguageMatcher([language, trailingSlash], null as never, null as never)
        ?.consumed,
    ).toEqual([language, trailingSlash]);
  });

  it('does not consume private, API or unsupported language roots', () => {
    for (const root of ['admin', 'shop', 'login', 'api', 'es', 'tr']) {
      expect(
        localizedPublicLanguageMatcher([new UrlSegment(root, {})], null as never, null as never),
      ).toBeNull();
    }
  });

  it('describes localized Home and Contact URLs without string replacement', () => {
    expect(localizedPublicRouteFromUrlTree(serializer.parse('/fr/?source=test#hero'))).toEqual({
      language: 'fr',
      page: 'home',
    });
    expect(localizedPublicRouteFromUrlTree(serializer.parse('/de/contact'))).toEqual({
      language: 'de',
      page: 'contact',
    });
    expect(localizedPublicRouteFromUrlTree(serializer.parse('/it/unknown'))).toBeNull();
    expect(localizedPublicRouteFromUrlTree(serializer.parse('/shop'))).toBeNull();
  });

  it('builds typed sibling navigation commands for future SEO metadata reuse', () => {
    expect(localizedPublicCommands('de', 'contact')).toEqual(['/', 'de', 'contact']);
    expect(localizedPublicCommands('en', 'home')).toEqual(['/', 'en']);
    expect(localizedPublicUrl('fr', 'home')).toBe('/fr/');
    expect(localizedPublicUrl('it', 'contact')).toBe('/it/contact');
  });
});
