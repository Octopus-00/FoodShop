import { ApplicationInitStatus } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { appConfig } from './app.config';
import { AuthSessionCoordinator } from './core/auth/auth-session-coordinator';
import { LocaleService } from './core/i18n/locale.service';
import { SeoService } from './core/seo/seo.service';

describe('appConfig initializers', () => {
  it('runs locale and Auth initialization independently during bootstrap', async () => {
    const locale = jasmine.createSpyObj<LocaleService>('LocaleService', ['initialize']);
    const auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', [
      'restoreSession',
    ]);
    const seo = jasmine.createSpyObj<SeoService>('SeoService', ['initialize']);
    locale.initialize.and.resolveTo();
    auth.restoreSession.and.returnValue(of(undefined));
    TestBed.configureTestingModule({
      providers: [
        ...(appConfig.providers ?? []),
        { provide: LocaleService, useValue: locale },
        { provide: SeoService, useValue: seo },
        { provide: AuthSessionCoordinator, useValue: auth },
      ],
    });

    const initialization = TestBed.inject(ApplicationInitStatus);
    await initialization.donePromise;

    expect(locale.initialize).toHaveBeenCalledOnceWith();
    expect(seo.initialize).toHaveBeenCalledOnceWith();
    expect(auth.restoreSession).toHaveBeenCalledOnceWith();
  });
});
