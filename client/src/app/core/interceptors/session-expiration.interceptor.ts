import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';

import { SessionExpirationCoordinator } from '../auth/session-expiration-coordinator';
import { SessionState } from '../session/session-state';

const EXCLUDED_AUTH_POSTS = new Set(['/auth/login', '/auth/logout']);

export const sessionExpirationInterceptor: HttpInterceptorFn = (request, next) => {
  const document = inject(DOCUMENT);
  const session = inject(SessionState);
  const expiration = inject(SessionExpirationCoordinator);
  const url = new URL(request.url, document.location.origin);
  const isExcludedAuthPost =
    request.method.toUpperCase() === 'POST' && EXCLUDED_AUTH_POSTS.has(url.pathname);

  return next(request).pipe(
    catchError((error: unknown) => {
      if (
        error instanceof HttpErrorResponse &&
        error.status === 401 &&
        url.origin === document.location.origin &&
        !isExcludedAuthPost &&
        session.status() === 'authenticated'
      ) {
        expiration.expire();
      }

      return throwError(() => error);
    }),
  );
};
