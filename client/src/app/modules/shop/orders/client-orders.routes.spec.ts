import { CLIENT_ORDER_ROUTES } from './client-orders.routes';
import { clientInvoiceGuard } from './client-invoice.guard';

describe('client order routes', () => {
  it('matches the dedicated invoice route before the generic order detail', () => {
    expect(CLIENT_ORDER_ROUTES.map((route) => route.path)).toEqual(['', ':id/invoice', ':id']);
    expect(CLIENT_ORDER_ROUTES[1].canActivate).toEqual([clientInvoiceGuard]);
    expect(CLIENT_ORDER_ROUTES[0].canActivate).toBeUndefined();
    expect(CLIENT_ORDER_ROUTES[2].canActivate).toBeUndefined();
  });
});
