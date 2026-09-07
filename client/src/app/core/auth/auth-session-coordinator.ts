import { HttpErrorResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { catchError, map, Observable, of, tap, throwError } from 'rxjs';

import { SessionState } from '../session/session-state';
import { AuthApiService } from './auth-api.service';

@Injectable({ providedIn: 'root' })
export class AuthSessionCoordinator {
  private readonly authApi = inject(AuthApiService);
  private readonly session = inject(SessionState);

  restoreSession(): Observable<void> {
    return this.authApi.me().pipe(
      tap((identity) => this.session.setAuthenticated(identity)),
      map(() => undefined),
      catchError((error: unknown) => {
        if (error instanceof HttpErrorResponse && error.status === 401) {
          this.session.setAnonymous();
          return of(undefined);
        }

        return throwError(() => error);
      }),
    );
  }

  logout(): Observable<void> {
    return this.authApi.logout().pipe(tap(() => this.session.setAnonymous()));
  }
}
