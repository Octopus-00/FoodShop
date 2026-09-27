import { Routes } from '@angular/router';

import { ClientOrderDetailPage } from './pages/detail/client-order-detail';
import { ClientInvoicePage } from './pages/invoice/client-invoice';
import { ClientOrderListPage } from './pages/list/client-order-list';
import { clientInvoiceGuard } from './client-invoice.guard';

/**
 * Routes de l'espace Commandes client chargé sous `/shop/orders`.
 * Le guard de branche est appliqué dans `app.routes.ts`; la facture ajoute une décision
 * plus restrictive, car toutes les identités autorisées à lire une commande ne peuvent
 * pas nécessairement lire sa facture.
 */
export const CLIENT_ORDER_ROUTES: Routes = [
  { path: '', pathMatch: 'full', component: ClientOrderListPage },
  // La route spécialisée doit précéder `:id`, qui accepterait sinon le même premier segment.
  { path: ':id/invoice', canActivate: [clientInvoiceGuard], component: ClientInvoicePage },
  { path: ':id', component: ClientOrderDetailPage },
];
