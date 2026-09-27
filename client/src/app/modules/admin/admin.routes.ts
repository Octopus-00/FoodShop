import { Routes } from '@angular/router';

import { AdminHomePage } from './pages/admin-home/admin-home';
import { AdminLayout } from './layouts/admin-layout/admin-layout';
import { AdminOrdersPage } from './pages/orders/admin-orders';
import { AdminOrderDetailPage } from './pages/order-detail/admin-order-detail';
import { AdminStockPageComponent } from './pages/stock/admin-stock';
import { AdminStockMovementsPage } from './pages/stock-movements/admin-stock-movements';
import { AdminPromotionsPage } from './pages/promotions/admin-promotions';
import { AdminUsersPage } from './pages/users/admin-users';
import { AdminCompaniesPage } from './pages/companies/admin-companies';
import { AdminProductsPage } from './pages/products/admin-products';
import { AdminProductCreatePage } from './pages/product-create/admin-product-create';
import { AdminProductEditPage } from './pages/product-edit/admin-product-edit';
import { AdminProductImportPage } from './pages/product-import/admin-product-import';
import { AdminSellerSettingsPage } from './pages/seller-settings/admin-seller-settings';
import { AdminInvoicePage } from './pages/invoice/admin-invoice';
import { AdminUserCreatePage } from './pages/user-create/admin-user-create';
import { AdminUserDetailPage } from './pages/user-detail/admin-user-detail';
import { AdminCompanyCreatePage } from './pages/company-create/admin-company-create';
import { AdminCompanyDetailPage } from './pages/company-detail/admin-company-detail';
import { AdminCompanyShopSchedulePage } from './pages/company-shop-schedule/admin-company-shop-schedule';
import { AdminDeliveryDaysPage } from './pages/delivery-days/admin-delivery-days';
import { AdminDeliveryExceptionsPage } from './pages/delivery-exceptions/admin-delivery-exceptions';
import { AdminCompanyShopDateExceptionsPage } from './pages/company-shop-date-exceptions/admin-company-shop-date-exceptions';
import { AdminTaxonomyPage } from './pages/taxonomy/admin-taxonomy';
import { AdminClaimsPage } from './pages/claims/admin-claims';
import { AdminClaimCreatePage } from './pages/claim-create/admin-claim-create';
import { AdminClaimDetailPage } from './pages/claim-detail/admin-claim-detail';
import { NotFoundPage } from '../../core/pages/not-found/not-found';

/**
 * Routes enfants de la feature Admin, chargées depuis la branche `/admin`.
 * `AdminLayout` fournit le cadre et le `router-outlet`; chaque enfant y affiche sa page.
 * La protection de la branche est appliquée par `adminGuard` dans `app.routes.ts`.
 */
export const ADMIN_ROUTES: Routes = [
  {
    path: '',
    component: AdminLayout,
    children: [
      { path: '', component: AdminHomePage },
      // Commandes et factures.
      { path: 'orders', component: AdminOrdersPage },
      { path: 'orders/:id/invoice', component: AdminInvoicePage },
      { path: 'orders/:id', component: AdminOrderDetailPage },
      // Réclamations. La route statique `new` reste avant `:id` pour ne pas être
      // interprétée comme un identifiant de réclamation.
      { path: 'claims', component: AdminClaimsPage },
      { path: 'claims/new', component: AdminClaimCreatePage },
      { path: 'claims/:id', component: AdminClaimDetailPage },
      // Catalogue. Les routes statiques de création/import précèdent la route dynamique.
      { path: 'products/new', component: AdminProductCreatePage },
      { path: 'products/import', component: AdminProductImportPage },
      { path: 'products/:id/edit', component: AdminProductEditPage },
      { path: 'products', component: AdminProductsPage },
      { path: 'catalog/categories', component: AdminTaxonomyPage },
      // Stock et promotions.
      { path: 'stock', component: AdminStockPageComponent },
      { path: 'stock/movements', component: AdminStockMovementsPage },
      { path: 'promotions', component: AdminPromotionsPage },
      // Utilisateurs et entreprises. Les routes `new` doivent précéder les détails `:id`.
      { path: 'users/new', component: AdminUserCreatePage },
      { path: 'users/:id', component: AdminUserDetailPage },
      { path: 'users', component: AdminUsersPage },
      { path: 'companies/new', component: AdminCompanyCreatePage },
      { path: 'companies/:id', component: AdminCompanyDetailPage },
      { path: 'companies', component: AdminCompaniesPage },
      // Paramètres opérationnels du vendeur, des livraisons et de l'accès Company.
      { path: 'settings/seller', component: AdminSellerSettingsPage },
      { path: 'settings/company-shop-schedule', component: AdminCompanyShopSchedulePage },
      { path: 'settings/delivery-days', component: AdminDeliveryDaysPage },
      { path: 'settings/delivery-exceptions', component: AdminDeliveryExceptionsPage },
      { path: 'settings/company-shop-date-exceptions', component: AdminCompanyShopDateExceptionsPage },
      // Cette wildcard reste la dernière route enfant pour conserver le layout Admin
      // autour de sa page 404.
      { path: '**', component: NotFoundPage },
    ],
  },
];
