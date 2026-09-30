import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';

import { SessionExpirationCoordinator } from '../auth/session-expiration-coordinator';
import { SessionState } from '../session/session-state';
import { stripApiPrefix } from '../http/api-url';

const EXCLUDED_AUTH_POSTS = new Set(['/auth/login', '/auth/logout']);

/**
 * Observe globalement les 401 same-origin pour synchroniser l'interface lorsqu'une
 * session authentifiée expire, tout en retransmettant l'erreur au demandeur initial.
 */
export const sessionExpirationInterceptor: HttpInterceptorFn = (request, next) => {
  const document = inject(DOCUMENT);
  const session = inject(SessionState);
  const expiration = inject(SessionExpirationCoordinator);
  const url = new URL(request.url, document.location.origin);
  const isExcludedAuthPost =
    request.method.toUpperCase() === 'POST' && EXCLUDED_AUTH_POSTS.has(stripApiPrefix(url.pathname));

  return next(request).pipe(
    catchError((error: unknown) => {
      if (
        error instanceof HttpErrorResponse &&
        error.status === 401 &&
        url.origin === document.location.origin &&
        !isExcludedAuthPost &&
        session.status() === 'authenticated'
      ) {
        // Un 401 de Login ne décrit pas l'expiration d'une session existante ; Logout
        // gère son propre échec. `/auth/me` en phase unknown est pareillement exclu
        // par l'état et reste sous la responsabilité de l'initializer.
        expiration.expire();
      }

      return throwError(() => error);
    }),
  );
};
