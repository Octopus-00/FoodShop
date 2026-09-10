import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from '../session/session-state';
import { shopGuard } from './shop.guard';

describe('shopGuard', () => {
  let session: SessionState;
  let router: Router;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    session = TestBed.inject(SessionState);
    router = TestBed.inject(Router);
  });

  for (const customerType of ['INDIVIDUAL', 'COMPANY'] as const) {
    it(`should allow a ${customerType} USER`, () => {
      session.setAuthenticated(identity('USER', customerType));
      expect(evaluate()).toBeTrue();
    });
  }

  it('should redirect an ADMIN to administration regardless of customer type', () => {
    session.setAuthenticated(identity('ADMIN', 'INDIVIDUAL'));
    expect(destination(evaluate())).toBe('/admin');
  });

  it('should redirect an EMPLOYEE to its orders', () => {
    session.setAuthenticated(identity('EMPLOYEE', 'COMPANY'));
    expect(destination(evaluate())).toBe('/shop/orders');
  });

  it('allows a correctly classified EMPLOYEE to enter the Shop context screen', () => {
    session.setAuthenticated(identity('EMPLOYEE', 'INDIVIDUAL'));
    expect(evaluate()).toBeTrue();
  });

  it('should redirect an anonymous visitor to login', () => {
    session.setAnonymous();
    expect(destination(evaluate())).toBe('/login');
  });

  it('should redirect an unknown session to home', () => {
    expect(destination(evaluate())).toBe('/');
  });

  function evaluate(): boolean | UrlTree {
    return TestBed.runInInjectionContext(
      () => shopGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot) as boolean | UrlTree,
    );
  }

  function destination(result: boolean | UrlTree): string {
    return router.serializeUrl(result as UrlTree);
  }
});

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity {
  return { userId: '42', email: 'person@example.invalid', role, customerType };
}
