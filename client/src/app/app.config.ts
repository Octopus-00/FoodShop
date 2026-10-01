import {
  ApplicationConfig,
  inject,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
  provideZoneChangeDetection,
} from '@angular/core';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { provideRouter } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';

import { csrfInterceptor } from './core/interceptors/csrf.interceptor';
import { sessionExpirationInterceptor } from './core/interceptors/session-expiration.interceptor';
import { apiPrefixInterceptor } from './core/interceptors/api-prefix.interceptor';
import { AuthSessionCoordinator } from './core/auth/auth-session-coordinator';
import { initializeAuthSession } from './core/auth/auth-session.initializer';
import { routes } from './app.routes';
import { foodshopTranslocoConfig } from './core/i18n/transloco.config';
import { FoodShopTranslocoLoader } from './core/i18n/transloco-loader';
import { LocaleService } from './core/i18n/locale.service';
import { SeoService } from './core/seo/seo.service';

/**
 * Configuration globale utilisée pendant le bootstrap standalone de FoodShop.
 * Les providers déclarés ici sont disponibles dans toute l'application.
 * Voir docs/angular/DOC-B-demarrage-et-structure.md.
 */
export const appConfig: ApplicationConfig = {
  providers: [
    // Remonte les erreurs navigateur non prises en charge vers le mécanisme global d'Angular.
    provideBrowserGlobalErrorListeners(),
    // Regroupe plusieurs événements proches dans un même cycle de détection afin d'éviter
    // des rafraîchissements inutiles de l'interface.
    provideZoneChangeDetection({ eventCoalescing: true }),
    // Installe le Router avec la table de routes racine de FoodShop.
    provideRouter(routes),
    provideTransloco({
      config: foodshopTranslocoConfig(),
      loader: FoodShopTranslocoLoader,
    }),
    // Installe un HttpClient partagé. Les interceptors s'appliquent à toutes les requêtes ;
    // leur logique de sécurité et d'expiration est détaillée dans DOC-D.
    provideHttpClient(
      withInterceptors([csrfInterceptor, sessionExpirationInterceptor, apiPrefixInterceptor]),
    ),
    // Résout et charge la locale avant le premier rendu sans retarder ni coupler
    // l'initialisation indépendante de la session Auth.
    provideAppInitializer(() => inject(LocaleService).initialize()),
    // Synchronise les métadonnées avec la destination finale du Router. Le service ne
    // modifie ni la locale active ni les règles de navigation.
    provideAppInitializer(() => inject(SeoService).initialize()),
    // La session est restaurée pendant l'initialisation afin que les premières décisions
    // de navigation reposent sur un état déjà déterminé.
    provideAppInitializer(() => initializeAuthSession(inject(AuthSessionCoordinator))),
  ]
};
