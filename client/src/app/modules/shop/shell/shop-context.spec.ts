import { TestBed } from '@angular/core/testing';
import { of, Subject } from 'rxjs';

import { AuthIdentity } from '../../../core/auth/auth.models';
import { SessionState } from '../../../core/session/session-state';
import { EmployeeCompaniesApiService } from '../data-access/employee-companies-api.service';
import { EmployeeCompany } from '../data-access/employee-companies-api.models';
import { ShopContextService } from './shop-context';

// Effects and isolated storage model Company selection across session changes without retaining another employee's context.
describe('ShopContextService', () => {
  let api: jasmine.SpyObj<EmployeeCompaniesApiService>;
  let session: SessionState;
  let context: ShopContextService;

  beforeEach(() => {
    api = jasmine.createSpyObj<EmployeeCompaniesApiService>('EmployeeCompaniesApiService', [
      'listEmployeeCompanies',
    ]);
    TestBed.configureTestingModule({
      providers: [
        { provide: EmployeeCompaniesApiService, useValue: api },
      ],
    });
    session = TestBed.inject(SessionState);
    context = TestBed.inject(ShopContextService);
    session.setAuthenticated(employee('42'));
  });

  it('keeps zero Companies as a valid ready state without cart context', () => {
    api.listEmployeeCompanies.and.returnValue(completed([]));
    context.initialize();

    expect(context.status()).toBe('ready');
    expect(context.companies()).toEqual([]);
    expect(context.selectedCompanyId()).toBeNull();
  });

  it('automatically selects the single accessible Company explicitly', () => {
    api.listEmployeeCompanies.and.returnValue(completed([company('9007199254740993', 'A')]));
    context.initialize();

    expect(context.selectedCompanyId()).toBe('9007199254740993');
    expect(context.selectedCompany()?.name).toBe('A');
  });

  it('requires an explicit choice when several Companies are accessible', () => {
    api.listEmployeeCompanies.and.returnValue(
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();

    expect(context.selectedCompanyId()).toBeNull();
    expect(context.selectCompany('20')).toBeTrue();
    expect(context.selectedCompany()?.name).toBe('B');
  });

  it('switches the selected Company within the accessible context', () => {
    api.listEmployeeCompanies.and.returnValue(
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();
    expect(context.selectedCompany()?.name).toBe('A');

    expect(context.selectCompany('20')).toBeTrue();
    expect(context.selectedCompanyId()).toBe('20');
    expect(context.selectedCompany()?.name).toBe('B');
  });

  it('rejects a stale or malformed Company selection', () => {
    api.listEmployeeCompanies.and.returnValue(completed([company('10', 'A')]));
    context.initialize();

    expect(context.selectCompany('20')).toBeFalse();
    expect(context.selectCompany('01')).toBeFalse();
    expect(context.selectedCompanyId()).toBe('10');
  });

  it('removes a stale selection on refresh and allows it again when restored', () => {
    api.listEmployeeCompanies.and.returnValues(
      completed([company('10', 'A'), company('20', 'B')]),
      completed([company('20', 'B')]),
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();

    context.refresh();
    expect(context.selectedCompanyId()).toBe('20');
    expect(context.selectedCompany()?.name).toBe('B');

    context.refresh();
    expect(context.selectCompany('10')).toBeTrue();
    expect(context.selectedCompany()?.name).toBe('A');
  });

  it('fails closed on a technical error and supports a later refresh', () => {
    const first = new Subject<readonly EmployeeCompany[]>();
    api.listEmployeeCompanies.and.returnValues(first, completed([company('10', 'A')]));
    context.initialize();
    expect(context.status()).toBe('loading');
    first.error(new Error('private failure'));

    expect(context.status()).toBe('error');
    expect(context.selectedCompanyId()).toBeNull();
    context.refresh();
    expect(context.status()).toBe('ready');
    expect(context.selectedCompanyId()).toBe('10');
  });

  it('resets context and ignores an old response after logout or another login', () => {
    const pending = new Subject<readonly EmployeeCompany[]>();
    api.listEmployeeCompanies.and.returnValues(pending, completed([company('20', 'B')]));
    context.initialize();
    session.setAnonymous();
    context.reset();
    pending.next([company('10', 'A')]);

    expect(context.status()).toBe('idle');
    expect(context.companies()).toEqual([]);
    session.setAuthenticated(employee('84'));
    context.initialize();
    expect(context.selectedCompanyId()).toBe('20');
  });

  it('reactively clears the selected Company when the authenticated session ends', () => {
    api.listEmployeeCompanies.and.returnValue(completed([company('10', 'A')]));
    context.initialize();
    expect(context.selectedCompanyId()).toBe('10');

    session.setAnonymous();
    TestBed.flushEffects();

    expect(context.status()).toBe('idle');
    expect(context.selectedCompanyId()).toBeNull();
  });

  it('reset clears the complete Employee context', () => {
    api.listEmployeeCompanies.and.returnValue(
      completed([company('10', 'A'), company('20', 'B')]),
    );
    context.initialize();
    expect(context.selectCompany('10')).toBeTrue();

    context.reset();

    expect(context.companies()).toEqual([]);
    expect(context.selectedCompanyId()).toBeNull();
    expect(context.selectedCompany()).toBeNull();
    expect(context.status()).toBe('idle');
  });

  it('reset invalidates an in-flight response while the Employee session remains authenticated', () => {
    const pending = new Subject<readonly EmployeeCompany[]>();
    api.listEmployeeCompanies.and.returnValue(pending);
    context.initialize();
    expect(context.status()).toBe('loading');

    context.reset();
    pending.next([company('10', 'A')]);

    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(employee('42'));
    expect(context.status()).toBe('idle');
    expect(context.companies()).toEqual([]);
    expect(context.selectedCompanyId()).toBeNull();
    expect(context.selectedCompany()).toBeNull();
  });

  it('does not call the Employee API for other identities', () => {
    for (const identity of [
      user('USER', 'INDIVIDUAL'),
      user('USER', 'COMPANY'),
      user('ADMIN', 'INDIVIDUAL'),
    ]) {
      session.setAuthenticated(identity);
      context.initialize();
    }
    expect(api.listEmployeeCompanies).not.toHaveBeenCalled();
  });
});

function completed(items: readonly EmployeeCompany[]) {
  return of(items);
}

function company(companyId: string, name: string): EmployeeCompany {
  return { companyId, name };
}

function employee(userId: string): AuthIdentity {
  return { userId, email: 'employee@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' };
}

function user(role: 'USER' | 'ADMIN', customerType: 'INDIVIDUAL' | 'COMPANY'): AuthIdentity {
  return { userId: '42', email: 'user@example.invalid', role, customerType };
}
