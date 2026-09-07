import { Routes } from '@angular/router';

import { CartPage } from './pages/cart/cart';
import { CatalogPage } from './pages/catalog/catalog';
import { OrderSuccessPage } from './pages/order-success/order-success';
import { CatalogState } from './state/catalog-state';

export const SHOP_ROUTES: Routes = [
  { path: 'cart', component: CartPage },
  { path: 'order-success/:orderNumber', component: OrderSuccessPage },
  { path: '', component: CatalogPage, providers: [CatalogState] },
];
