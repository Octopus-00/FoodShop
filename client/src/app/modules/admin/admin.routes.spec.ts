import { ADMIN_ROUTES } from './admin.routes';
import { AdminUserCreatePage } from './pages/user-create/admin-user-create';

describe('ADMIN_ROUTES users', () => {
  it('resolves the dedicated create page without adding edit routes', () => {
    const children = ADMIN_ROUTES[0].children ?? [];
    expect(children.find((route) => route.path === 'users/new')?.component).toBe(AdminUserCreatePage);
    expect(children.some((route) => route.path === 'users/:id' || route.path === 'users/:id/edit')).toBeFalse();
  });
});
