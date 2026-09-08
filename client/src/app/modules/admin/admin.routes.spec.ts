import { ADMIN_ROUTES } from './admin.routes';
import { AdminUserCreatePage } from './pages/user-create/admin-user-create';
import { AdminUserDetailPage } from './pages/user-detail/admin-user-detail';

describe('ADMIN_ROUTES users', () => {
  it('resolves the static create route before the dynamic detail route', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'users/new')?.component).toBe(AdminUserCreatePage);
    expect(children.find((route) => route.path === 'users/:id')?.component).toBe(AdminUserDetailPage);
    expect(children.findIndex((route) => route.path === 'users/new')).toBeLessThan(children.findIndex((route) => route.path === 'users/:id'));
  });
});
