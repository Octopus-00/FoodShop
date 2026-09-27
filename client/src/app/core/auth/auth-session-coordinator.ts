import { HttpErrorResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { catchError, map, Observable, of, tap, throwError } from 'rxjs';

import { SessionState } from '../session/session-state';
import { AuthApiService } from './auth-api.service';

/** Coordonne les appels Auth qui provoquent une transition du `SessionState`. */
@Injectable({ providedIn: 'root' })
export class AuthSessionCoordinator {
  private readonly authApi = inject(AuthApiService);
  private readonly session = inject(SessionState);

  restoreSession(): Observable<void> {
    // Une réponse 200 prouve la session et fournit l'identité autoritaire à exposer.
    return this.authApi.me().pipe(
      tap((identity) => this.session.setAuthenticated(identity)),
      map(() => undefined),
      catchError((error: unknown) => {
        // Seul un 401 prouve ici l'absence de session. Une panne réseau ou serveur
        // est retransmise et ne transforme pas artificiellement `unknown` en anonymous.
        if (error instanceof HttpErrorResponse && error.status === 401) {
          this.session.setAnonymous();
          return of(undefined);
        }

        return throwError(() => error);
      }),
    );
  }

  logout(): Observable<void> {
    // L'état local devient anonymous uniquement après confirmation du serveur.
    return this.authApi.logout().pipe(tap(() => this.session.setAnonymous()));
  }
}
