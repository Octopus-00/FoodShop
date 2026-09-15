import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, provideRouter, Router, RouterStateSnapshot, UrlTree } from '@angular/router';

import { AuthIdentity } from '../../core/auth/auth.models';
import { SessionState } from '../../core/session/session-state';
import { employeeCartContextGuard } from './employee-cart-context.guard';
import { ShopContextService } from './shell/shop-context';

describe('employeeCartContextGuard', () => {
  let context: ContextStub;
  let session: SessionState;
  let router: Router;

  beforeEach(() => {
    context = new ContextStub();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: ShopContextService, useValue: context },
      ],
    });
    session = TestBed.inject(SessionState);
    router = TestBed.inject(Router);
  });

  for (const customerType of ['INDIVIDUAL', 'COMPANY'] as const) {
    it(`allows a ${customerType} USER`, () => {
      session.setAuthenticated(identity('USER', customerType));

      expect(evaluate()).toBeTrue();
      expectNoContextAction();
    });
  }

  it('allows an EMPLOYEE with a selected Company', () => {
    session.setAuthenticated(identity('EMPLOYEE', 'INDIVIDUAL'));
    context.selectedCompanyId.set('10');

    expect(evaluate()).toBeTrue();
    expectNoContextAction();
  });

  it('redirects an EMPLOYEE without a selected Company to the Shop context screen', () => {
    session.setAuthenticated(identity('EMPLOYEE', 'INDIVIDUAL'));

    expect(destination(evaluate())).toBe('/shop');
    expectNoContextAction();
  });

  it('leaves an unexpectedly classified EMPLOYEE to the parent shopGuard', () => {
    session.setAuthenticated(identity('EMPLOYEE', 'COMPANY'));

    expect(evaluate()).toBeTrue();
    expectNoContextAction();
  });

  it('leaves an anonymous session to the parent shopGuard', () => {
    session.setAnonymous();

    expect(evaluate()).toBeTrue();
    expectNoContextAction();
  });

  it('leaves an unknown session to the parent shopGuard', () => {
    expect(evaluate()).toBeTrue();
    expectNoContextAction();
  });

  function evaluate(): boolean | UrlTree {
    return TestBed.runInInjectionContext(
      () => employeeCartContextGuard(
        {} as ActivatedRouteSnapshot,
        {} as RouterStateSnapshot,
      ) as boolean | UrlTree,
    );
  }

  function destination(result: boolean | UrlTree): string {
    return router.serializeUrl(result as UrlTree);
  }

  function expectNoContextAction(): void {
    expect(context.initialize).not.toHaveBeenCalled();
    expect(context.refresh).not.toHaveBeenCalled();
    expect(context.selectCompany).not.toHaveBeenCalled();
  }
});

class ContextStub {
  readonly selectedCompanyId = signal<string | null>(null);
  readonly initialize = jasmine.createSpy('initialize');
  readonly refresh = jasmine.createSpy('refresh');
  readonly selectCompany = jasmine.createSpy('selectCompany');
}

function identity(role: AuthIdentity['role'], customerType: AuthIdentity['customerType']): AuthIdentity {
  return { userId: '42', email: 'person@example.invalid', role, customerType };
}
