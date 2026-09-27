import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SessionState } from '../session/session-state';

/**
 * Guard générique conservé et testé pour une route demandant simplement une
 * session authentifiée. Les routes actuelles emploient des guards plus spécialisés.
 */
export const authGuard: CanActivateFn = () => {
  const session = inject(SessionState);
  const router = inject(Router);

  if (session.status() === 'authenticated' && session.identity() !== null) {
    return true;
  }

  // Un UrlTree demande au Router de rediriger sans lancer une navigation impérative.
  // `unknown` reste distinct d'un anonymous confirmé et revient prudemment à l'accueil.
  return router.parseUrl(session.status() === 'anonymous' ? '/login' : '/');
};
