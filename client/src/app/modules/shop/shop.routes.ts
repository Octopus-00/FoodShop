import { Routes } from '@angular/router';

import { individualProfileGuard } from '../../core/guards/individual-profile.guard';
import { CartPage } from './pages/cart/cart';
import { CatalogGatePage } from './pages/catalog-gate/catalog-gate';
import { OrderSuccessPage } from './pages/order-success/order-success';
import { ProfilePage } from './profile/page/profile';
import { CatalogState } from './state/catalog-state';
import { NotFoundPage } from '../../core/pages/not-found/not-found';
import { employeeCartContextGuard } from './employee-cart-context.guard';

export const SHOP_ROUTES: Routes = [
  { path: 'profile', canActivate: [individualProfileGuard], component: ProfilePage },
  { path: 'cart', canActivate: [employeeCartContextGuard], component: CartPage },
  { path: 'order-success/:orderNumber', component: OrderSuccessPage },
  { path: '', component: CatalogGatePage, providers: [CatalogState] },
  { path: '**', component: NotFoundPage },
];
