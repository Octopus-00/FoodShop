import { Routes } from '@angular/router';

import { ClientOrderDetailPage } from './pages/detail/client-order-detail';
import { ClientInvoicePage } from './pages/invoice/client-invoice';
import { ClientOrderListPage } from './pages/list/client-order-list';
import { clientInvoiceGuard } from './client-invoice.guard';

export const CLIENT_ORDER_ROUTES: Routes = [
  { path: '', pathMatch: 'full', component: ClientOrderListPage },
  { path: ':id/invoice', canActivate: [clientInvoiceGuard], component: ClientInvoicePage },
  { path: ':id', component: ClientOrderDetailPage },
];
