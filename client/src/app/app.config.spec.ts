import { ApplicationInitStatus } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { appConfig } from './app.config';
import { AuthSessionCoordinator } from './core/auth/auth-session-coordinator';
import { LocaleService } from './core/i18n/locale.service';

describe('appConfig initializers', () => {
  it('runs locale and Auth initialization independently during bootstrap', async () => {
    const locale = jasmine.createSpyObj<LocaleService>('LocaleService', ['initialize']);
    const auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', [
      'restoreSession',
    ]);
    locale.initialize.and.resolveTo();
    auth.restoreSession.and.returnValue(of(undefined));
    TestBed.configureTestingModule({
      providers: [
        ...(appConfig.providers ?? []),
        { provide: LocaleService, useValue: locale },
        { provide: AuthSessionCoordinator, useValue: auth },
      ],
    });

    const initialization = TestBed.inject(ApplicationInitStatus);
    await initialization.donePromise;

    expect(locale.initialize).toHaveBeenCalledOnceWith();
    expect(auth.restoreSession).toHaveBeenCalledOnceWith();
  });
});
