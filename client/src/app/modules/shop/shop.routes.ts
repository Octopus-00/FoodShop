import { Routes } from '@angular/router';

import { individualProfileGuard } from '../../core/guards/individual-profile.guard';
import { CartPage } from './pages/cart/cart';
import { CatalogGatePage } from './pages/catalog-gate/catalog-gate';
import { OrderSuccessPage } from './pages/order-success/order-success';
import { ProfilePage } from './profile/page/profile';
import { CatalogState } from './state/catalog-state';
import { NotFoundPage } from '../../core/pages/not-found/not-found';
import { employeeCartContextGuard } from './employee-cart-context.guard';

/**
 * Routes de la feature Shop après le `shopGuard` racine.
 * Les guards locaux ajoutent les contraintes propres au profil et au contexte Employee.
 */
export const SHOP_ROUTES: Routes = [
  { path: 'profile', canActivate: [individualProfileGuard], component: ProfilePage },
  { path: 'cart', canActivate: [employeeCartContextGuard], component: CartPage },
  // Le numéro métier reçu après checkout devient un paramètre de l'écran de succès.
  { path: 'order-success/:orderNumber', component: OrderSuccessPage },
  // `CatalogState` est fourni par la route catalogue : son instance suit la durée de vie
  // de cette branche et ne devient pas un état global inutile pour le reste de l'application.
  { path: '', component: CatalogGatePage, providers: [CatalogState] },
  // Toujours garder la wildcard en dernier pour les URLs Shop inconnues.
  { path: '**', component: NotFoundPage },
];
