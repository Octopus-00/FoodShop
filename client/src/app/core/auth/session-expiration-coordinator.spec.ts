import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { SessionState } from '../session/session-state';
import { AuthIdentity } from './auth.models';
import {
  SESSION_EXPIRED_MESSAGE,
  SessionExpirationCoordinator,
} from './session-expiration-coordinator';

const IDENTITY: AuthIdentity = {
  userId: '42',
  email: 'client@example.invalid',
  role: 'USER',
  customerType: 'INDIVIDUAL',
};

describe('SessionExpirationCoordinator', () => {
  let coordinator: SessionExpirationCoordinator;
  let session: SessionState;
  let router: jasmine.SpyObj<Router>;

  beforeEach(() => {
    router = jasmine.createSpyObj<Router>('Router', ['navigate']);
    router.navigate.and.resolveTo(true);
    TestBed.configureTestingModule({
      providers: [{ provide: Router, useValue: router }],
    });
    session = TestBed.inject(SessionState);
    coordinator = TestBed.inject(SessionExpirationCoordinator);
  });

  it('expires an authenticated session before navigating once to login', () => {
    session.setAuthenticated(IDENTITY);

    coordinator.expire();

    expect(session.status()).toBe('anonymous');
    expect(coordinator.consumeMessage()).toBe(SESSION_EXPIRED_MESSAGE);
    expect(router.navigate).toHaveBeenCalledOnceWith(['/login'], { replaceUrl: true });
  });

  it('deduplicates synchronous expiration attempts through the session transition', () => {
    session.setAuthenticated(IDENTITY);

    coordinator.expire();
    coordinator.expire();
    coordinator.expire();

    expect(router.navigate).toHaveBeenCalledTimes(1);
    expect(coordinator.consumeMessage()).toBe(SESSION_EXPIRED_MESSAGE);
  });

  it('ignores an anonymous session', () => {
    session.setAnonymous();

    coordinator.expire();

    expect(router.navigate).not.toHaveBeenCalled();
    expect(coordinator.consumeMessage()).toBeNull();
  });

  it('ignores an unknown session', () => {
    coordinator.expire();

    expect(router.navigate).not.toHaveBeenCalled();
    expect(coordinator.consumeMessage()).toBeNull();
  });

  it('handles a later expiration after a new authentication', () => {
    session.setAuthenticated(IDENTITY);
    coordinator.expire();
    expect(coordinator.consumeMessage()).toBe(SESSION_EXPIRED_MESSAGE);

    session.setAuthenticated({ ...IDENTITY, userId: '84' });
    coordinator.expire();

    expect(session.status()).toBe('anonymous');
    expect(router.navigate).toHaveBeenCalledTimes(2);
    expect(coordinator.consumeMessage()).toBe(SESSION_EXPIRED_MESSAGE);
  });

  it('consumes the expiration message only once', () => {
    session.setAuthenticated(IDENTITY);
    coordinator.expire();

    expect(coordinator.consumeMessage()).toBe(SESSION_EXPIRED_MESSAGE);
    expect(coordinator.consumeMessage()).toBeNull();
  });

  it('keeps the session anonymous when navigation fails', async () => {
    router.navigate.and.rejectWith(new Error('router unavailable'));
    session.setAuthenticated(IDENTITY);

    coordinator.expire();
    await Promise.resolve();

    expect(session.status()).toBe('anonymous');
    expect(coordinator.consumeMessage()).toBe(SESSION_EXPIRED_MESSAGE);
  });
});
