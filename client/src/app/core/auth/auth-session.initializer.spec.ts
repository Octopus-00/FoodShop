import { Subject, throwError } from 'rxjs';

import { AuthSessionCoordinator } from './auth-session-coordinator';
import { initializeAuthSession } from './auth-session.initializer';

describe('initializeAuthSession', () => {
  it('should call restoreSession and remain pending until it completes', () => {
    const restoration = new Subject<void>();
    const coordinator = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', [
      'restoreSession',
    ]);
    coordinator.restoreSession.and.returnValue(restoration);
    let completed = false;

    initializeAuthSession(coordinator).subscribe({ complete: () => (completed = true) });

    expect(coordinator.restoreSession).toHaveBeenCalledOnceWith();
    expect(completed).toBeFalse();

    restoration.complete();
    expect(completed).toBeTrue();
  });

  it('should let bootstrap complete after a controlled technical failure', () => {
    const coordinator = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', [
      'restoreSession',
    ]);
    coordinator.restoreSession.and.returnValue(throwError(() => new Error('technical detail')));
    let completed = false;
    let receivedError = false;

    initializeAuthSession(coordinator).subscribe({
      complete: () => (completed = true),
      error: () => (receivedError = true),
    });

    expect(completed).toBeTrue();
    expect(receivedError).toBeFalse();
  });
});
