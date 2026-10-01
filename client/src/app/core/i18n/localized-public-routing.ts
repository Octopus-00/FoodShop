import { inject } from '@angular/core';
import {
  CanActivateFn,
  DefaultUrlSerializer,
  PRIMARY_OUTLET,
  UrlSerializer,
  UrlMatcher,
  UrlSegment,
  UrlTree,
} from '@angular/router';

import { LocaleService } from './locale.service';
import { isSupportedLanguage, SupportedLanguage } from './supported-languages';

export type LocalizedPublicPage = 'home' | 'contact';

export interface LocalizedPublicRoute {
  readonly language: SupportedLanguage;
  readonly page: LocalizedPublicPage;
}

/**
 * Angular's prerenderer requires literal client routes and cannot analyze an UrlMatcher.
 * Normalize only localized Home URLs while preserving their public trailing-slash form.
 */
export class LocalizedPublicUrlSerializer extends DefaultUrlSerializer implements UrlSerializer {
  override parse(url: string): UrlTree {
    return super.parse(url.replace(/^\/(fr|de|it|en)\/(?=([?#]|$))/, '/$1'));
  }

  override serialize(tree: UrlTree): string {
    const serialized = super.serialize(tree);
    return serialized.replace(/^\/(fr|de|it|en)(?=([?#]|$))/, '/$1/');
  }
}

/** Match exactly one supported language segment without consuming private route roots. */
export const localizedPublicLanguageMatcher: UrlMatcher = (segments) => {
  const language = segments[0]?.path;
  if (!isSupportedLanguage(language)) {
    return null;
  }
  const consumed =
    segments.length === 2 && segments[1].path === '' ? [segments[0], segments[1]] : [segments[0]];
  return {
    consumed,
    posParams: { lang: new UrlSegment(language, segments[0].parameters) },
  };
};

/** The URL language is authoritative and an explicit visit persists the user's choice. */
export const localizedPublicLocaleGuard: CanActivateFn = async (route) => {
  // Les routes publiques sont littérales pour être compatibles avec le prerender Angular.
  // Le fallback paramMap conserve l'utilité du guard dans les tests et compositions typées.
  const language = route.paramMap.get('lang') ?? route.routeConfig?.path;
  if (!isSupportedLanguage(language)) {
    return false;
  }

  const locale = inject(LocaleService);
  await locale.setLanguage(language);
  return locale.activeLanguage() === language;
};

export function localizedPublicCommands(
  language: SupportedLanguage,
  page: LocalizedPublicPage,
): string[] {
  return page === 'contact' ? ['/', language, 'contact'] : ['/', language];
}

export function localizedPublicUrl(
  language: SupportedLanguage,
  page: LocalizedPublicPage,
): string {
  return page === 'contact' ? `/${language}/contact` : `/${language}/`;
}

/** Parse only the two public localized shapes; query parameters and fragments are irrelevant. */
export function localizedPublicRouteFromUrlTree(url: UrlTree): LocalizedPublicRoute | null {
  const rawSegments =
    url.root.children[PRIMARY_OUTLET]?.segments.map((segment) => segment.path) ?? [];
  const segments = rawSegments.at(-1) === '' ? rawSegments.slice(0, -1) : rawSegments;
  const language = segments[0];
  if (!isSupportedLanguage(language)) {
    return null;
  }
  if (segments.length === 1) {
    return { language, page: 'home' };
  }
  if (segments.length === 2 && segments[1] === 'contact') {
    return { language, page: 'contact' };
  }
  return null;
}
