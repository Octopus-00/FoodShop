import { individualProfileGuard } from '../../../core/guards/individual-profile.guard';
import { SHOP_ROUTES } from '../shop.routes';
import { ProfilePage } from './page/profile';

describe('profile route', () => {
  it('registers /shop/profile with its dedicated guard', () => {
    const route = SHOP_ROUTES.find((candidate) => candidate.path === 'profile');
    expect(route?.component).toBe(ProfilePage);
    expect(route?.canActivate).toEqual([individualProfileGuard]);
  });
});
