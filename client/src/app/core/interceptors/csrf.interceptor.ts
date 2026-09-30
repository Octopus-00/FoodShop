import { DOCUMENT } from '@angular/common';
import { HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';

import { readCookieValue } from './cookie.util';
import { stripApiPrefix } from '../http/api-url';

const CSRF_HEADER_NAME = 'X-CSRF-Token';
const CSRF_COOKIE_NAMES = ['__Host-foodshop_csrf', 'foodshop_csrf'] as const;
const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS']);
const PUBLIC_AUTH_MUTATIONS = new Set([
  '/auth/login',
  '/auth/forgot-password',
  '/auth/set-password',
  '/auth/reset-password',
]);

/**
 * Ajoute la preuve CSRF aux mutations internes qui peuvent utiliser la session
 * navigateur. Le cookie CSRF est lisible précisément pour permettre ce double
 * envoi cookie + header ; le cookie de session n'a pas à l'être.
 */
export const csrfInterceptor: HttpInterceptorFn = (request, next) => {
  const document = inject(DOCUMENT);
  const url = new URL(request.url, document.location.origin);

  if (
    // Les méthodes considérées sûres par ce contrat et les mutations Auth publiques
    // n'ont pas besoin du header. Le contrôle d'origine évite surtout de divulguer
    // le token local à un serveur externe.
    SAFE_METHODS.has(request.method.toUpperCase()) ||
    url.origin !== document.location.origin ||
    PUBLIC_AUTH_MUTATIONS.has(stripApiPrefix(url.pathname))
  ) {
    return next(request);
  }

  const tokens = CSRF_COOKIE_NAMES.map((name) => readCookieValue(document.cookie, name)).filter(
    (value): value is string => value !== null && value !== '',
  );

  // Les deux noms couvrent les contextes prévus, mais une seule valeur non vide
  // doit être disponible ; en cas d'ambiguïté, l'API reste juge de la requête.
  if (tokens.length !== 1) {
    return next(request);
  }

  // Les requêtes HTTP sont immuables : `clone` crée la variante portant le header.
  return next(request.clone({ setHeaders: { [CSRF_HEADER_NAME]: tokens[0] } }));
};
