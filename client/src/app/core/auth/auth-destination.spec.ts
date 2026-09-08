import { destinationForIdentity } from './auth-destination';
import { AuthIdentity } from './auth.models';

describe('destinationForIdentity', () => {
  const identity = (role: AuthIdentity['role'], customerType: AuthIdentity['customerType']) =>
    ({ userId: '42', email: 'person@example.invalid', role, customerType }) as const;

  it('should prioritize the ADMIN role over its required customer type', () => {
    expect(destinationForIdentity(identity('ADMIN', 'INDIVIDUAL'))).toBe('/admin');
  });

  it('should send an individual USER to the shop', () => {
    expect(destinationForIdentity(identity('USER', 'INDIVIDUAL'))).toBe('/shop');
  });

  it('should send a company USER to the shop', () => {
    expect(destinationForIdentity(identity('USER', 'COMPANY'))).toBe('/shop');
  });

  it('should send an EMPLOYEE to their historical orders', () => {
    expect(destinationForIdentity(identity('EMPLOYEE', 'COMPANY'))).toBe('/shop/orders');
  });
});
