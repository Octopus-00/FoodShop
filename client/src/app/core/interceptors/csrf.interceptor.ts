import { DOCUMENT } from '@angular/common';
import { HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';

import { readCookieValue } from './cookie.util';

const CSRF_HEADER_NAME = 'X-CSRF-Token';
const CSRF_COOKIE_NAMES = ['__Host-foodshop_csrf', 'foodshop_csrf'] as const;
const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS']);
const PUBLIC_AUTH_MUTATIONS = new Set([
  '/auth/login',
  '/auth/forgot-password',
  '/auth/set-password',
  '/auth/reset-password',
]);

export const csrfInterceptor: HttpInterceptorFn = (request, next) => {
  const document = inject(DOCUMENT);
  const url = new URL(request.url, document.location.origin);

  if (
    SAFE_METHODS.has(request.method.toUpperCase()) ||
    url.origin !== document.location.origin ||
    PUBLIC_AUTH_MUTATIONS.has(url.pathname)
  ) {
    return next(request);
  }

  const tokens = CSRF_COOKIE_NAMES.map((name) => readCookieValue(document.cookie, name)).filter(
    (value): value is string => value !== null && value !== '',
  );

  if (tokens.length !== 1) {
    return next(request);
  }

  return next(request.clone({ setHeaders: { [CSRF_HEADER_NAME]: tokens[0] } }));
};
