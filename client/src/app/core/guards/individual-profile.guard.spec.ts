import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from '../session/session-state';
import { individualProfileGuard } from './individual-profile.guard';

describe('individualProfileGuard', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([])] }));

  it('allows only USER + INDIVIDUAL', () => {
    TestBed.inject(SessionState).setAuthenticated(identity('USER', 'INDIVIDUAL'));
    expect(evaluate()).toBeTrue();
  });

  for (const test of [
    { role: 'USER', customerType: 'COMPANY', destination: '/shop' },
    { role: 'EMPLOYEE', customerType: 'INDIVIDUAL', destination: '/shop/orders' },
    { role: 'ADMIN', customerType: 'INDIVIDUAL', destination: '/admin' },
  ] as const) {
    it(`redirects ${test.role} + ${test.customerType} safely`, () => {
      TestBed.inject(SessionState).setAuthenticated(identity(test.role, test.customerType));
      expect(destination(evaluate())).toBe(test.destination);
    });
  }

  it('redirects anonymous and unknown sessions safely', () => {
    TestBed.inject(SessionState).setAnonymous();
    expect(destination(evaluate())).toBe('/login');
    TestBed.inject(SessionState).reset();
    expect(destination(evaluate())).toBe('/');
  });

  function evaluate(): boolean | UrlTree {
    return TestBed.runInInjectionContext(
      () => individualProfileGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot) as boolean | UrlTree,
    );
  }

  function destination(value: boolean | UrlTree): string {
    return TestBed.inject(Router).serializeUrl(value as UrlTree);
  }
});

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity {
  return { userId: '42', email: 'person@example.invalid', role, customerType };
}
