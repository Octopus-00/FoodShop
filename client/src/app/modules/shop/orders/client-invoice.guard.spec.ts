import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../../../core/auth/auth.models';
import { SessionState } from '../../../core/session/session-state';
import { clientInvoiceGuard } from './client-invoice.guard';

describe('clientInvoiceGuard', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([])] }));

  for (const customerType of ['INDIVIDUAL', 'COMPANY'] as const) {
    it(`allows a ${customerType} USER`, () => {
      TestBed.inject(SessionState).setAuthenticated(identity('USER', customerType));
      expect(evaluate()).toBeTrue();
    });
  }

  for (const customerType of ['INDIVIDUAL', 'COMPANY'] as const) {
    it(`redirects an ${customerType} EMPLOYEE to orders`, () => {
      TestBed.inject(SessionState).setAuthenticated(identity('EMPLOYEE', customerType));
      expect(destination(evaluate())).toBe('/shop/orders');
    });
  }

  it('leaves anonymous, unknown and ADMIN identities to the parent guard', () => {
    const session = TestBed.inject(SessionState);
    session.setAnonymous();
    expect(evaluate()).toBeTrue();
    session.reset();
    expect(evaluate()).toBeTrue();
    session.setAuthenticated(identity('ADMIN', 'INDIVIDUAL'));
    expect(evaluate()).toBeTrue();
  });

  function evaluate(): boolean | UrlTree {
    return TestBed.runInInjectionContext(
      () => clientInvoiceGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot) as boolean | UrlTree,
    );
  }

  function destination(value: boolean | UrlTree): string {
    return TestBed.inject(Router).serializeUrl(value as UrlTree);
  }
});

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity {
  return { userId: '42', email: 'person@example.invalid', role, customerType };
}
