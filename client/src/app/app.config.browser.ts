import {
  ApplicationConfig,
  inject,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
} from '@angular/core';

import { AuthSessionCoordinator } from './core/auth/auth-session-coordinator';
import { initializeAuthSession } from './core/auth/auth-session.initializer';

/** Providers qui ne doivent être exécutés que par le bootstrap navigateur. */
export const browserConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // La restauration de session précède les premières décisions de navigation privées,
    // mais n'est jamais exécutée pendant le prerender statique.
    provideAppInitializer(() => initializeAuthSession(inject(AuthSessionCoordinator))),
  ],
};
