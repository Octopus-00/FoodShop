import { DOCUMENT } from '@angular/common';
import { HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';

import { apiUrl, isBackendApiPath } from '../http/api-url';

/** Adds the browser/Nginx namespace to same-origin HttpClient API requests. */
export const apiPrefixInterceptor: HttpInterceptorFn = (request, next) => {
  const document = inject(DOCUMENT);
  const url = new URL(request.url, document.location.origin);

  if (
    url.origin !== document.location.origin ||
    !isBackendApiPath(url.pathname) ||
    url.pathname === '/api' ||
    url.pathname.startsWith('/api/')
  ) {
    return next(request);
  }

  const prefixedPath = apiUrl(`${url.pathname}${url.search}${url.hash}`);
  const isAbsolute = /^[a-z][a-z\d+.-]*:/i.test(request.url) || request.url.startsWith('//');
  const prefixedUrl = isAbsolute ? new URL(prefixedPath, url.origin).toString() : prefixedPath;
  return next(request.clone({ url: prefixedUrl }));
};
