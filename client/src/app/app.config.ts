import {
  ApplicationConfig,
  inject,
  provideAppInitializer,
  provideZoneChangeDetection,
} from '@angular/core';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import {
  provideClientHydration,
  withEventReplay,
  withNoHttpTransferCache,
} from '@angular/platform-browser';
import { provideRouter, UrlSerializer } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';

import { csrfInterceptor } from './core/interceptors/csrf.interceptor';
import { sessionExpirationInterceptor } from './core/interceptors/session-expiration.interceptor';
import { apiPrefixInterceptor } from './core/interceptors/api-prefix.interceptor';
import { routes } from './app.routes';
import { foodshopTranslocoConfig } from './core/i18n/transloco.config';
import { FoodShopTranslocoLoader } from './core/i18n/transloco-loader';
import { LocaleService } from './core/i18n/locale.service';
import { LocalizedPublicUrlSerializer } from './core/i18n/localized-public-routing';
import { SeoService } from './core/seo/seo.service';

/**
 * Configuration globale utilisée pendant le bootstrap standalone de FoodShop.
 * Les providers déclarés ici sont disponibles dans toute l'application.
 * Voir docs/angular/DOC-B-demarrage-et-structure.md.
 */
export const appConfig: ApplicationConfig = {
  providers: [
    // Regroupe plusieurs événements proches dans un même cycle de détection afin d'éviter
    // des rafraîchissements inutiles de l'interface.
    provideZoneChangeDetection({ eventCoalescing: true }),
    // Installe le Router avec la table de routes racine de FoodShop.
    provideRouter(routes),
    { provide: UrlSerializer, useClass: LocalizedPublicUrlSerializer },
    provideTransloco({
      config: foodshopTranslocoConfig(),
      loader: FoodShopTranslocoLoader,
    }),
    // Installe un HttpClient partagé. Les interceptors s'appliquent à toutes les requêtes ;
    // leur logique de sécurité et d'expiration est détaillée dans DOC-D.
    provideHttpClient(
      withInterceptors([csrfInterceptor, sessionExpirationInterceptor, apiPrefixInterceptor]),
    ),
    // Le HTML public est hydraté sans sérialiser de réponses HTTP sensibles. Les actions
    // réalisées avant la fin de l'hydratation sont rejouées une fois Angular prêt.
    provideClientHydration(withNoHttpTransferCache(), withEventReplay()),
    // Résout et charge la locale avant le premier rendu sans retarder ni coupler
    // l'initialisation indépendante de la session Auth.
    provideAppInitializer(() => inject(LocaleService).initialize()),
    // Synchronise les métadonnées avec la destination finale du Router. Le service ne
    // modifie ni la locale active ni les règles de navigation.
    provideAppInitializer(() => inject(SeoService).initialize()),
  ]
};
