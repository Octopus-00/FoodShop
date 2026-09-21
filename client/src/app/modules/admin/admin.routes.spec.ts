import { ADMIN_ROUTES } from './admin.routes';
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
import { AdminProductCreatePage } from './pages/product-create/admin-product-create';
import { AdminProductEditPage } from './pages/product-edit/admin-product-edit';
import { AdminProductImportPage } from './pages/product-import/admin-product-import';

describe('ADMIN_ROUTES users', () => {
  it('resolves the static Product routes before the dynamic edit route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'products/new')?.component).toBe(AdminProductCreatePage);
    expect(children.find((route) => route.path === 'products/import')?.component).toBe(AdminProductImportPage);
    expect(children.find((route) => route.path === 'products/:id/edit')?.component).toBe(AdminProductEditPage);
    expect(children.findIndex((route) => route.path === 'products/import')).toBeLessThan(
      children.findIndex((route) => route.path === 'products/:id/edit'),
    );
  });

  it('resolves the static create route before the dynamic detail route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'users/new')?.component).toBe(AdminUserCreatePage);
    expect(children.find((route) => route.path === 'users/:id')?.component).toBe(AdminUserDetailPage);
    expect(children.findIndex((route) => route.path === 'users/new')).toBeLessThan(children.findIndex((route) => route.path === 'users/:id'));
  });

  it('resolves the static Company create route before the detail route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'companies/new')?.component).toBe(AdminCompanyCreatePage);
    expect(children.find((route) => route.path === 'companies/:id')?.component).toBe(AdminCompanyDetailPage);
    expect(children.findIndex((route) => route.path === 'companies/new')).toBeLessThan(children.findIndex((route) => route.path === 'companies/:id'));
  });

  it('exposes the global Company Shop schedule route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'settings/company-shop-schedule')?.component).toBe(AdminCompanyShopSchedulePage);
  });

  it('exposes the global delivery days route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'settings/delivery-days')?.component).toBe(
      AdminDeliveryDaysPage,
    );
  });

  it('exposes the delivery exceptions route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'settings/delivery-exceptions')?.component).toBe(
      AdminDeliveryExceptionsPage,
    );
    expect(children.find((route) => route.path === 'settings/company-shop-date-exceptions')?.component).toBe(
      AdminCompanyShopDateExceptionsPage,
    );
  });

  it('exposes the dedicated Admin taxonomy route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'catalog/categories')?.component).toBe(
      AdminTaxonomyPage,
    );
  });

  it('exposes Claims list, create and detail with the static route first', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'claims')?.component).toBe(AdminClaimsPage);
    expect(children.find((route) => route.path === 'claims/new')?.component).toBe(AdminClaimCreatePage);
    expect(children.find((route) => route.path === 'claims/:id')?.component).toBe(AdminClaimDetailPage);
    expect(children.findIndex((route) => route.path === 'claims/new')).toBeLessThan(
      children.findIndex((route) => route.path === 'claims/:id'),
    );
  });
});
