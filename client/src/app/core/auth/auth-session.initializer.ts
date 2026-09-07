import { catchError, EMPTY, Observable } from 'rxjs';

import { AuthSessionCoordinator } from './auth-session-coordinator';

export function initializeAuthSession(coordinator: AuthSessionCoordinator): Observable<void> {
  return coordinator.restoreSession().pipe(catchError(() => EMPTY));
}
