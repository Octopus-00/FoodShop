import { Routes } from '@angular/router';

import { adminGuard } from './core/guards/admin.guard';
import { guestGuard } from './core/guards/guest.guard';
import { shopGuard } from './core/guards/shop.guard';
import { customerOrdersGuard } from './core/guards/customer-orders.guard';
import { NotFoundPage } from './core/pages/not-found/not-found';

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
  {
    path: 'shop',
    canActivate: [shopGuard],
    loadChildren: () =>
      import('./modules/shop/shop.routes').then(({ SHOP_ROUTES }) => SHOP_ROUTES),
  },
  {
    path: '',
    loadChildren: () =>
      import('./modules/public/public.routes').then(({ PUBLIC_ROUTES }) => PUBLIC_ROUTES),
  },
  { path: '**', component: NotFoundPage },
];
