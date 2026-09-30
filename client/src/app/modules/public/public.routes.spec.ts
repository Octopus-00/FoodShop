import { ContactPage } from './pages/contact/contact';
import { PUBLIC_ROUTES } from './public.routes';

describe('public routes', () => {
  it('resolves the localized relative contact child without an authentication guard', () => {
    const contact = PUBLIC_ROUTES[0].children?.find((route) => route.path === 'contact');

    expect(contact?.component).toBe(ContactPage);
    expect(contact?.canActivate).toBeUndefined();
    expect(PUBLIC_ROUTES[0].canActivate).toBeUndefined();
  });
});
