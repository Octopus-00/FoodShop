import { CLIENT_ORDER_ROUTES } from './client-orders.routes';

describe('client order routes', () => {
  it('matches the dedicated invoice route before the generic order detail', () => {
    expect(CLIENT_ORDER_ROUTES.map((route) => route.path)).toEqual(['', ':id/invoice', ':id']);
  });
});
