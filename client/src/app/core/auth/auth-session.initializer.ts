import { catchError, EMPTY, Observable } from 'rxjs';

import { AuthSessionCoordinator } from './auth-session-coordinator';

/**
 * Raccorde la restauration de session au bootstrap : les premières navigations
 * démarrent avec une session déterminée lorsque l'API répond. Une panne technique
 * ne bloque toutefois pas tout Angular et conserve l'état prudent `unknown`.
 */
export function initializeAuthSession(coordinator: AuthSessionCoordinator): Observable<void> {
  return coordinator.restoreSession().pipe(catchError(() => EMPTY));
}
