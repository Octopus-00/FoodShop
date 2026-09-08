import { Routes } from '@angular/router';

import { ClientOrderDetailPage } from './pages/detail/client-order-detail';
import { ClientOrderListPage } from './pages/list/client-order-list';

export const CLIENT_ORDER_ROUTES: Routes = [
  { path: '', pathMatch: 'full', component: ClientOrderListPage },
  { path: ':id', component: ClientOrderDetailPage },
];
