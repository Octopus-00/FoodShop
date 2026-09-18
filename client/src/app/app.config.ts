import {
  ApplicationConfig,
  inject,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
  provideZoneChangeDetection,
} from '@angular/core';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { provideRouter } from '@angular/router';

import { csrfInterceptor } from './core/interceptors/csrf.interceptor';
import { sessionExpirationInterceptor } from './core/interceptors/session-expiration.interceptor';
import { AuthSessionCoordinator } from './core/auth/auth-session-coordinator';
import { initializeAuthSession } from './core/auth/auth-session.initializer';
import { routes } from './app.routes';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideZoneChangeDetection({ eventCoalescing: true }),
    provideRouter(routes),
    provideHttpClient(withInterceptors([csrfInterceptor, sessionExpirationInterceptor])),
    provideAppInitializer(() => initializeAuthSession(inject(AuthSessionCoordinator))),
  ]
};
