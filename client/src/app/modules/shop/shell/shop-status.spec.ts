import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';

import { SessionState } from '../../../core/session/session-state';
import { ShopStatus } from '../data-access/shop-status-api.models';
import { ShopStatusApiService } from '../data-access/shop-status-api.service';
import { ShopContextService } from './shop-context';
import { ShopStatusService } from './shop-status';

// Explicit effect flushing makes the asynchronous Shop availability side effects observable before each assertion.
describe('ShopStatusService', () => {
  const selectedCompanyId = signal<string | null>(null);
  let api: jasmine.SpyObj<ShopStatusApiService>;
  let session: SessionState;
  let service: ShopStatusService;

  beforeEach(() => {
    selectedCompanyId.set(null);
    api = jasmine.createSpyObj<ShopStatusApiService>('ShopStatusApiService', ['getStatus']);
    TestBed.configureTestingModule({
      providers: [
        ShopStatusService,
        { provide: ShopStatusApiService, useValue: api },
        { provide: ShopContextService, useValue: { selectedCompanyId } },
      ],
    });
    session = TestBed.inject(SessionState);
    service = TestBed.inject(ShopStatusService);
  });

  it('does not call the status API for Individual', () => {
    session.setAuthenticated({ userId: '1', email: 'i@example.invalid', role: 'USER', customerType: 'INDIVIDUAL' });
    TestBed.flushEffects();
    expect(service.state()).toBe('open');
    expect(api.getStatus).not.toHaveBeenCalled();
  });

  it('loads a Company main account without a query context', () => {
    const response = new Subject<ShopStatus>();
    api.getStatus.and.returnValue(response);
    session.setAuthenticated({ userId: '2', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    TestBed.flushEffects();
    expect(api.getStatus).toHaveBeenCalledOnceWith(undefined);
    expect(service.state()).toBe('loading');
    response.next({ open: false, timezone: 'Europe/Zurich' });
    expect(service.state()).toBe('closed');
  });

  it('recovers from a technical error after an explicit refresh', () => {
    const initial = new Subject<ShopStatus>();
    const retry = new Subject<ShopStatus>();
    api.getStatus.and.returnValues(initial, retry);
    session.setAuthenticated({ userId: '2', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    TestBed.flushEffects();

    expect(api.getStatus).toHaveBeenCalledOnceWith(undefined);
    expect(service.state()).toBe('loading');
    expect(service.timezone()).toBeNull();

    initial.error(new Error('technical failure'));
    expect(service.state()).toBe('error');
    expect(service.timezone()).toBeNull();

    service.refresh();
    expect(api.getStatus).toHaveBeenCalledTimes(2);
    expect(api.getStatus.calls.argsFor(1)).toEqual([undefined]);
    expect(service.state()).toBe('loading');
    expect(service.timezone()).toBeNull();

    retry.next({ open: true, timezone: 'Europe/Zurich' });
    expect(service.state()).toBe('open');
    expect(service.timezone()).toBe('Europe/Zurich');
  });

  it('ignores a stale response after refresh', () => {
    const initial = new Subject<ShopStatus>();
    const retry = new Subject<ShopStatus>();
    api.getStatus.and.returnValues(initial, retry);
    session.setAuthenticated({ userId: '2', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    TestBed.flushEffects();

    expect(api.getStatus).toHaveBeenCalledOnceWith(undefined);
    service.refresh();
    expect(api.getStatus).toHaveBeenCalledTimes(2);

    retry.next({ open: false, timezone: 'Europe/Zurich' });
    expect(service.state()).toBe('closed');
    expect(service.timezone()).toBe('Europe/Zurich');

    initial.next({ open: true, timezone: 'UTC' });
    expect(service.state()).toBe('closed');
    expect(service.timezone()).toBe('Europe/Zurich');
  });

  it('requires Employee context then opens without calling the temporal status API', () => {
    session.setAuthenticated({ userId: '3', email: 'e@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' });
    TestBed.flushEffects();
    expect(service.state()).toBe('context-required');
    selectedCompanyId.set('9007199254740993');
    TestBed.flushEffects();
    expect(service.state()).toBe('open');
    selectedCompanyId.set('9223372036854775807');
    TestBed.flushEffects();
    expect(service.state()).toBe('open');
    expect(api.getStatus).not.toHaveBeenCalled();
  });

  it('does not mark an Employee closed from the Company-only temporal error', () => {
    session.setAuthenticated({ userId: '3', email: 'e@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' });
    selectedCompanyId.set('9');
    TestBed.flushEffects();
    service.markClosed();
    expect(service.state()).toBe('open');
  });

  it('resets on logout and ignores an in-flight response', () => {
    const response = new Subject<ShopStatus>();
    api.getStatus.and.returnValue(response);
    session.setAuthenticated({ userId: '2', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    TestBed.flushEffects();
    session.setAnonymous();
    TestBed.flushEffects();
    response.next({ open: true, timezone: 'Europe/Zurich' });
    expect(service.state()).toBe('idle');
  });
});
