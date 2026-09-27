import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from '../session/session-state';
import { authGuard } from './auth.guard';

// Each guard runs inside Angular injection context; returned UrlTrees are inspected to prove declarative redirection without triggering navigation side effects.
describe('authGuard', () => {
  let session: SessionState;
  let router: Router;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    session = TestBed.inject(SessionState);
    router = TestBed.inject(Router);
  });

  it('should allow an authenticated identity', () => {
    session.setAuthenticated(identity('USER', 'INDIVIDUAL'));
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
      () => authGuard({} as ActivatedRouteSnapshot, {} as RouterStateSnapshot) as boolean | UrlTree,
    );
  }

  function destination(result: boolean | UrlTree): string {
    return router.serializeUrl(result as UrlTree);
  }
});

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity {
  return { userId: '42', email: 'person@example.invalid', role, customerType };
}
