import { Routes } from '@angular/router';

import { adminGuard } from './core/guards/admin.guard';
import { guestGuard } from './core/guards/guest.guard';
import { shopGuard } from './core/guards/shop.guard';
import { customerOrdersGuard } from './core/guards/customer-orders.guard';
import {
  localizedPublicLocaleGuard,
} from './core/i18n/localized-public-routing';
import { SUPPORTED_LANGUAGES } from './core/i18n/supported-languages';
import { NotFoundPage } from './core/pages/not-found/not-found';

/**
 * Table de routes racine de FoodShop.
 * Les grandes features sont chargées à la demande avec `loadChildren`, qui retourne ici
 * des tableaux de routes standalone. Les guards orientent la navigation ; l'API Go reste
 * l'autorité pour les permissions. Voir docs/angular/DOC-C-routing-lazy-loading-layouts.md.
 */
export const routes: Routes = [
  {
    path: 'admin',
    canActivate: [adminGuard],
    loadChildren: () =>
      import('./modules/admin/admin.routes').then(({ ADMIN_ROUTES }) => ADMIN_ROUTES),
  },
  {
    path: 'login',
    canActivate: [guestGuard],
    loadChildren: () =>
      import('./modules/auth/auth.routes').then(({ AUTH_ROUTES }) => AUTH_ROUTES),
  },
  {
    path: 'forgot-password',
    loadChildren: () =>
      import('./modules/auth/auth.routes').then(({ FORGOT_PASSWORD_ROUTES }) => FORGOT_PASSWORD_ROUTES),
  },
  {
    path: 'set-password',
    loadChildren: () =>
      import('./modules/auth/auth.routes').then(({ SET_PASSWORD_ROUTES }) => SET_PASSWORD_ROUTES),
  },
  {
    path: 'reset-password',
    loadChildren: () =>
      import('./modules/auth/auth.routes').then(({ RESET_PASSWORD_ROUTES }) => RESET_PASSWORD_ROUTES),
  },
  {
    path: 'shop/orders',
    canActivate: [customerOrdersGuard],
    loadChildren: () =>
      import('./modules/shop/orders/client-orders.routes').then(({ CLIENT_ORDER_ROUTES }) => CLIENT_ORDER_ROUTES),
  },
  // La branche spécialisée `/shop/orders` doit précéder `/shop`. Sinon la branche Shop
  // pourrait consommer le préfixe puis traiter `orders` avec sa propre wildcard.
  {
    path: 'shop',
    canActivate: [shopGuard],
    loadChildren: () =>
      import('./modules/shop/shop.routes').then(({ SHOP_ROUTES }) => SHOP_ROUTES),
  },
  // Angular refuse de prerender une route cliente définie par UrlMatcher. Les quatre
  // racines littérales conservent la même allowlist stricte et rendent le contrat statique
  // vérifiable sans accepter une langue arbitraire.
  ...SUPPORTED_LANGUAGES.map((language) => ({
    path: language,
    canActivate: [localizedPublicLocaleGuard],
    runGuardsAndResolvers: 'pathParamsChange' as const,
    loadChildren: () =>
      import('./modules/public/public.routes').then(({ PUBLIC_ROUTES }) => PUBLIC_ROUTES),
  })),
  // Compatibilité SPA transitoire. Les redirects HTTP définitifs relèveront de SEO-01/Nginx.
  { path: 'contact', pathMatch: 'full', redirectTo: 'fr/contact' },
  { path: '', pathMatch: 'full', redirectTo: 'fr' },
  // Toujours garder la wildcard en dernier : elle capture toute URL racine non reconnue.
  { path: '**', component: NotFoundPage },
];
