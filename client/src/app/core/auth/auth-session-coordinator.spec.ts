import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom, of, throwError } from 'rxjs';

import { SessionState } from '../session/session-state';
import { AuthApiService } from './auth-api.service';
import { AuthIdentity } from './auth.models';
import { AuthSessionCoordinator } from './auth-session-coordinator';

const USER_A: AuthIdentity = {
  userId: '42',
  email: 'first@example.invalid',
  role: 'USER',
  customerType: 'INDIVIDUAL',
};

const USER_B: AuthIdentity = {
  userId: '84',
  email: 'second@example.invalid',
  role: 'ADMIN',
  customerType: 'INDIVIDUAL',
};

describe('AuthSessionCoordinator', () => {
  let authApi: jasmine.SpyObj<AuthApiService>;
  let session: SessionState;
  let coordinator: AuthSessionCoordinator;

  beforeEach(() => {
    authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['me', 'logout']);
    TestBed.configureTestingModule({ providers: [{ provide: AuthApiService, useValue: authApi }] });
    session = TestBed.inject(SessionState);
    coordinator = TestBed.inject(AuthSessionCoordinator);
  });

  it('should authenticate with the exact identity returned by /auth/me', async () => {
    authApi.me.and.returnValue(of(USER_A));

    await firstValueFrom(coordinator.restoreSession());

    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(USER_A);
  });

  it('should become anonymous and complete normally after a 401', async () => {
    authApi.me.and.returnValue(
      throwError(() => new HttpErrorResponse({ status: 401, statusText: 'Unauthorized' })),
    );

    await firstValueFrom(coordinator.restoreSession());

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
  });

  it('should keep an unknown session and propagate a server error', async () => {
    const failure = new HttpErrorResponse({ status: 500, statusText: 'Internal Server Error' });
    authApi.me.and.returnValue(throwError(() => failure));

    await expectAsync(firstValueFrom(coordinator.restoreSession())).toBeRejectedWith(failure);

    expect(session.status()).toBe('unknown');
    expect(session.identity()).toBeNull();
  });

  it('should keep an unknown session and propagate a network error', async () => {
    const failure = new HttpErrorResponse({ status: 0, statusText: 'Unknown Error' });
    authApi.me.and.returnValue(throwError(() => failure));

    await expectAsync(firstValueFrom(coordinator.restoreSession())).toBeRejectedWith(failure);

    expect(session.status()).toBe('unknown');
  });

  it('should clear a previously authenticated identity after a 401', async () => {
    session.setAuthenticated(USER_A);
    authApi.me.and.returnValue(throwError(() => new HttpErrorResponse({ status: 401 })));

    await firstValueFrom(coordinator.restoreSession());

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
  });

  it('should replace a previous identity with the current server identity', async () => {
    session.setAuthenticated(USER_A);
    authApi.me.and.returnValue(of(USER_B));

    await firstValueFrom(coordinator.restoreSession());

    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(USER_B);
  });

  it('should become anonymous after logout succeeds', async () => {
    session.setAuthenticated(USER_A);
    authApi.logout.and.returnValue(of(undefined));

    await firstValueFrom(coordinator.logout());

    expect(session.status()).toBe('anonymous');
    expect(session.identity()).toBeNull();
  });

  it('should preserve the authenticated session and propagate a logout error', async () => {
    const failure = new HttpErrorResponse({ status: 500, statusText: 'Internal Server Error' });
    session.setAuthenticated(USER_A);
    authApi.logout.and.returnValue(throwError(() => failure));

    await expectAsync(firstValueFrom(coordinator.logout())).toBeRejectedWith(failure);

    expect(session.status()).toBe('authenticated');
    expect(session.identity()).toEqual(USER_A);
  });
});
