import { ApplicationInitStatus, mergeApplicationConfig } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { appConfig } from './app.config';
import { browserConfig } from './app.config.browser';
import { AuthSessionCoordinator } from './core/auth/auth-session-coordinator';
import { LocaleService } from './core/i18n/locale.service';
import { SeoService } from './core/seo/seo.service';

describe('appConfig initializers', () => {
  it('keeps the common bootstrap universal and does not restore Auth', async () => {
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
    expect(auth.restoreSession).not.toHaveBeenCalled();
  });

  it('restores Auth when the browser-only configuration is merged', async () => {
    const locale = jasmine.createSpyObj<LocaleService>('LocaleService', ['initialize']);
    const auth = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', [
      'restoreSession',
    ]);
    const seo = jasmine.createSpyObj<SeoService>('SeoService', ['initialize']);
    locale.initialize.and.resolveTo();
    auth.restoreSession.and.returnValue(of(undefined));
    TestBed.configureTestingModule({
      providers: [
        ...(mergeApplicationConfig(appConfig, browserConfig).providers ?? []),
        { provide: LocaleService, useValue: locale },
        { provide: SeoService, useValue: seo },
        { provide: AuthSessionCoordinator, useValue: auth },
      ],
    });

    await TestBed.inject(ApplicationInitStatus).donePromise;

    expect(locale.initialize).toHaveBeenCalledOnceWith();
    expect(seo.initialize).toHaveBeenCalledOnceWith();
    expect(auth.restoreSession).toHaveBeenCalledOnceWith();
  });
});
