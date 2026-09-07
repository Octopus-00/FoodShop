import { TestBed } from '@angular/core/testing';

import { AuthIdentity } from '../auth/auth.models';
import { SessionState } from './session-state';

describe('SessionState', () => {
  let state: SessionState;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    state = TestBed.inject(SessionState);
  });

  it('should start with an undetermined session', () => {
    expect(state.status()).toBe('unknown');
    expect(state.identity()).toBeNull();
    expect(state.isAuthenticated()).toBeFalse();
  });

  it('should establish an authenticated session', () => {
    const identity = individualIdentity('42');

    state.setAuthenticated(identity);

    expect(state.status()).toBe('authenticated');
    expect(state.identity()).toEqual(identity);
    expect(state.isAuthenticated()).toBeTrue();
  });

  it('should expose an immutable copy of the authenticated identity', () => {
    const identity = {
      userId: '42',
      email: 'client@example.invalid',
      role: 'USER' as const,
      customerType: 'INDIVIDUAL' as const,
    };

    state.setAuthenticated(identity);
    const storedIdentity = state.identity();
    identity.email = 'mutated@example.invalid';

    expect(storedIdentity).not.toBe(identity);
    expect(Object.isFrozen(storedIdentity)).toBeTrue();
    expect(storedIdentity?.email).toBe('client@example.invalid');
  });

  it('should become anonymous and clear the identity', () => {
    state.setAuthenticated(individualIdentity('42'));

    state.setAnonymous();

    expect(state.status()).toBe('anonymous');
    expect(state.identity()).toBeNull();
    expect(state.isAuthenticated()).toBeFalse();
  });

  it('should replace every field from a previous identity', () => {
    state.setAuthenticated(individualIdentity('42'));
    const replacement: AuthIdentity = {
      userId: '84',
      email: 'employee@example.invalid',
      role: 'EMPLOYEE',
      customerType: 'COMPANY',
    };

    state.setAuthenticated(replacement);

    expect(state.identity()).toEqual(replacement);
    expect(state.identity()?.userId).not.toBe('42');
  });

  it('should reset a known session to the undetermined state', () => {
    state.setAnonymous();

    state.reset();

    expect(state.status()).toBe('unknown');
    expect(state.identity()).toBeNull();
    expect(state.isAuthenticated()).toBeFalse();
  });
});

function individualIdentity(userId: string): AuthIdentity {
  return {
    userId,
    email: 'client@example.invalid',
    role: 'USER',
    customerType: 'INDIVIDUAL',
  };
}
