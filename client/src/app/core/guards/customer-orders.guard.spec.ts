import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from '../session/session-state';
import { customerOrdersGuard } from './customer-orders.guard';

describe('customerOrdersGuard', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([])] }));
  for (const profile of [identity('USER', 'INDIVIDUAL'), identity('USER', 'COMPANY'), identity('EMPLOYEE', 'INDIVIDUAL')]) {
    it(`allows ${profile.role}/${profile.customerType}`, () => { TestBed.inject(SessionState).setAuthenticated(profile); expect(evaluate()).toBeTrue(); });
  }
  it('redirects anonymous to login and ADMIN to admin', () => {
    TestBed.inject(SessionState).setAnonymous(); expect(destination(evaluate())).toBe('/login');
    TestBed.inject(SessionState).setAuthenticated(identity('ADMIN', 'INDIVIDUAL')); expect(destination(evaluate())).toBe('/admin');
  });
  function evaluate(): boolean | UrlTree { return TestBed.runInInjectionContext(() => customerOrdersGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot) as boolean | UrlTree); }
  function destination(value: boolean | UrlTree): string { return TestBed.inject(Router).serializeUrl(value as UrlTree); }
});

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity { return { userId: '42', email: 'person@example.invalid', role, customerType }; }
