import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from '../session/session-state';
import { adminGuard } from './admin.guard';

describe('adminGuard', () => {
  let session: SessionState;
  let router: Router;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    session = TestBed.inject(SessionState);
    router = TestBed.inject(Router);
  });

  it('should authorize ADMIN by role despite its individual customer type', () => {
    session.setAuthenticated(identity('ADMIN', 'INDIVIDUAL'));
    expect(evaluate()).toBeTrue();
  });

  for (const test of [
    { name: 'individual USER', identity: identity('USER', 'INDIVIDUAL'), destination: '/shop' },
    { name: 'company USER', identity: identity('USER', 'COMPANY'), destination: '/shop' },
    { name: 'EMPLOYEE', identity: identity('EMPLOYEE', 'COMPANY'), destination: '/shop/orders' },
  ]) {
    it(`should redirect an authenticated ${test.name}`, () => {
      session.setAuthenticated(test.identity);
      expect(destination(evaluate())).toBe(test.destination);
    });
  }

  it('should redirect an anonymous visitor to login', () => {
    session.setAnonymous();
    expect(destination(evaluate())).toBe('/login');
  });

  it('should redirect an unknown session to home', () => {
    expect(destination(evaluate())).toBe('/');
  });

  function evaluate(): boolean | UrlTree {
    return TestBed.runInInjectionContext(
      () => adminGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot) as boolean | UrlTree,
    );
  }

  function destination(result: boolean | UrlTree): string {
    return router.serializeUrl(result as UrlTree);
  }
});

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity {
  return { userId: '42', email: 'person@example.invalid', role, customerType };
}
