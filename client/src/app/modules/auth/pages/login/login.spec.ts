import { HttpErrorResponse } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { provideTransloco, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom, Subject, of, throwError } from 'rxjs';

import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { AuthIdentity } from '../../../../core/auth/auth.models';
import {
  SESSION_EXPIRED_MESSAGE,
  SessionExpirationCoordinator,
} from '../../../../core/auth/session-expiration-coordinator';
import { SessionState } from '../../../../core/session/session-state';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { LoginPage } from './login';

const IDENTITY: AuthIdentity = {
  userId: '42',
  email: 'client@example.invalid',
  role: 'USER',
  customerType: 'INDIVIDUAL',
};

describe('LoginPage', () => {
  let fixture: ComponentFixture<LoginPage>;
  let page: LoginPage;
  let authApi: jasmine.SpyObj<AuthApiService>;
  let session: jasmine.SpyObj<SessionState>;
  let sessionExpiration: jasmine.SpyObj<SessionExpirationCoordinator>;
  let router: jasmine.SpyObj<Router>;

  beforeEach(async () => {
    authApi = jasmine.createSpyObj<AuthApiService>('AuthApiService', ['login']);
    session = jasmine.createSpyObj<SessionState>('SessionState', ['setAuthenticated']);
    sessionExpiration = jasmine.createSpyObj<SessionExpirationCoordinator>(
      'SessionExpirationCoordinator',
      ['consumeMessage'],
    );
    sessionExpiration.consumeMessage.and.returnValue(null);
    router = jasmine.createSpyObj<Router>('Router', ['navigateByUrl']);
    router.navigateByUrl.and.resolveTo(true);

    await TestBed.configureTestingModule({
      imports: [LoginPage],
      providers: [
        { provide: AuthApiService, useValue: authApi },
        { provide: SessionState, useValue: session },
        { provide: SessionExpirationCoordinator, useValue: sessionExpiration },
        { provide: Router, useValue: router },
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
      ],
    }).compileComponents();

    const transloco = TestBed.inject(TranslocoService);
    await firstValueFrom(transloco.load('fr'));
    transloco.setActiveLang('fr');

    fixture = TestBed.createComponent(LoginPage);
    page = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('offers the public forgot-password route', () => {
    const fixture = TestBed.createComponent(LoginPage);
    fixture.detectChanges();
    const link = fixture.nativeElement.querySelector('a.forgot-link') as HTMLAnchorElement;
    expect(link.textContent).toContain('Mot de passe oublié');
    expect(link.getAttribute('href')).toBe('/forgot-password');
  });

  it('should create with an invalid empty form', () => {
    expect(page).toBeTruthy();
    expect(page.loginForm.getRawValue()).toEqual({ email: '', password: '' });
    expect(page.loginForm.invalid).toBeTrue();
  });

  it('displays and consumes the session-expiration message once accessibly', () => {
    fixture.destroy();
    sessionExpiration.consumeMessage.and.returnValue(SESSION_EXPIRED_MESSAGE);
    fixture = TestBed.createComponent(LoginPage);
    page = fixture.componentInstance;
    fixture.detectChanges();

    const alert = fixture.nativeElement.querySelector('[role="alert"]') as HTMLElement;
    expect(alert.textContent).toContain(SESSION_EXPIRED_MESSAGE);
    expect(sessionExpiration.consumeMessage).toHaveBeenCalledTimes(2);

    fixture.destroy();
    sessionExpiration.consumeMessage.and.returnValue(null);
    fixture = TestBed.createComponent(LoginPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).toBeNull();
  });

  it('should validate email format and require a password', () => {
    page.loginForm.controls.email.setValue('invalid');
    expect(page.loginForm.controls.email.hasError('email')).toBeTrue();

    page.loginForm.controls.email.setValue('client@example.invalid');
    expect(page.loginForm.controls.email.valid).toBeTrue();
    expect(page.loginForm.controls.password.hasError('required')).toBeTrue();
  });

  it('should mark an invalid form and never call the API', () => {
    page.submit();

    expect(page.loginForm.controls.email.touched).toBeTrue();
    expect(page.loginForm.controls.password.touched).toBeTrue();
    expect(authApi.login).not.toHaveBeenCalled();
  });

  it('should send exact values and prevent concurrent submissions', () => {
    const response = new Subject<AuthIdentity>();
    authApi.login.and.returnValue(response);
    page.loginForm.setValue({ email: 'client@example.invalid', password: '  secret  ' });

    page.submit();
    page.submit();
    fixture.detectChanges();

    expect(authApi.login).toHaveBeenCalledOnceWith({
      email: 'client@example.invalid',
      password: '  secret  ',
    });
    expect(page.isSubmitting()).toBeTrue();
    const submitButton: HTMLButtonElement = fixture.nativeElement.querySelector(
      'button[type="submit"]',
    );
    expect(submitButton.disabled).toBeTrue();
  });

  it('should authenticate an individual USER and navigate to the shop', () => {
    authApi.login.and.returnValue(of(IDENTITY));
    page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

    page.submit();

    expect(session.setAuthenticated).toHaveBeenCalledOnceWith(IDENTITY);
    expect(router.navigateByUrl).toHaveBeenCalledOnceWith('/shop');
    expect(page.isSubmitting()).toBeFalse();
    expect(page.sessionExpirationMessage()).toBeNull();
  });

  it('keeps invalid credentials distinct from an expiration message', () => {
    fixture.destroy();
    sessionExpiration.consumeMessage.and.returnValue(SESSION_EXPIRED_MESSAGE);
    fixture = TestBed.createComponent(LoginPage);
    page = fixture.componentInstance;
    fixture.detectChanges();
    authApi.login.and.returnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 401,
            error: { error: { code: 'invalid_credentials' } },
          }),
      ),
    );
    page.loginForm.setValue({ email: IDENTITY.email, password: 'wrong' });

    page.submit();
    fixture.detectChanges();

    expect(page.sessionExpirationMessage()).toBeNull();
    expect(page.loginError()).toBe('auth.feedback.invalidCredentials');
    expect(fixture.nativeElement.querySelectorAll('[role="alert"]').length).toBe(1);
  });

  it('should prioritize an ADMIN role and navigate to administration', () => {
    const admin: AuthIdentity = { ...IDENTITY, role: 'ADMIN' };
    authApi.login.and.returnValue(of(admin));
    page.loginForm.setValue({ email: admin.email, password: 'secret' });

    page.submit();

    expect(session.setAuthenticated).toHaveBeenCalledOnceWith(admin);
    expect(router.navigateByUrl).toHaveBeenCalledOnceWith('/admin');
  });

  it('should authenticate a company USER and navigate to the shop', () => {
    const company: AuthIdentity = { ...IDENTITY, customerType: 'COMPANY' };
    authApi.login.and.returnValue(of(company));
    page.loginForm.setValue({ email: company.email, password: 'secret' });

    page.submit();

    expect(session.setAuthenticated).toHaveBeenCalledOnceWith(company);
    expect(router.navigateByUrl).toHaveBeenCalledOnceWith('/shop');
  });

  it('should expose a controlled error when navigation rejects', async () => {
    authApi.login.and.returnValue(of(IDENTITY));
    router.navigateByUrl.and.rejectWith(new Error('technical router detail'));
    page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

    page.submit();
    await fixture.whenStable();

    expect(session.setAuthenticated).toHaveBeenCalledOnceWith(IDENTITY);
    expect(page.loginError()).toBe('auth.feedback.navigationUnavailable');
    expect(page.loginError()).not.toContain('technical');
  });

  it('should remain authenticated and expose a controlled error when navigation returns false', async () => {
    authApi.login.and.returnValue(of(IDENTITY));
    router.navigateByUrl.and.resolveTo(false);
    page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

    page.submit();
    await fixture.whenStable();

    expect(session.setAuthenticated).toHaveBeenCalledOnceWith(IDENTITY);
    expect(page.loginError()).toBe('auth.feedback.navigationUnavailable');
  });

  it('should display the public invalid-credentials message without navigating', () => {
    authApi.login.and.returnValue(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 401,
            error: { error: { code: 'invalid_credentials' } },
          }),
      ),
    );
    page.loginForm.setValue({ email: IDENTITY.email, password: 'wrong' });

    page.submit();
    fixture.detectChanges();

    expect(page.loginError()).toBe('auth.feedback.invalidCredentials');
    expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).not.toContain('invalid_credentials');
    expect(router.navigateByUrl).not.toHaveBeenCalled();
  });

  it('should hide technical details for an unavailable service', () => {
    authApi.login.and.returnValue(
      throwError(() => new HttpErrorResponse({ status: 500, statusText: 'Internal SQL failure' })),
    );
    page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

    page.submit();

    expect(page.loginError()).toBe('auth.feedback.unavailable');
    expect(page.loginError()).not.toContain('SQL');
  });

  for (const status of [400, 403, 413, 415, 422]) {
    it(`should expose one controlled client-error message for HTTP ${status}`, () => {
      authApi.login.and.returnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status,
              error: { error: { code: 'SENSITIVE_SERVER_CODE' } },
            }),
        ),
      );
      page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

      page.submit();

      expect(page.loginError()).toBe('auth.feedback.invalidRequest');
      expect(session.setAuthenticated).not.toHaveBeenCalled();
      expect(router.navigateByUrl).not.toHaveBeenCalled();
      expect(page.isSubmitting()).toBeFalse();
    });
  }

  it('should expose an unavailable-service message for a network failure', () => {
    authApi.login.and.returnValue(throwError(() => new HttpErrorResponse({ status: 0 })));
    page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

    page.submit();

    expect(page.loginError()).toBe('auth.feedback.unavailable');
    expect(session.setAuthenticated).not.toHaveBeenCalled();
    expect(router.navigateByUrl).not.toHaveBeenCalled();
  });

  it('should clear an old error and allow a retry', () => {
    authApi.login.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 500 })),
      of(IDENTITY),
    );
    page.loginForm.setValue({ email: IDENTITY.email, password: 'secret' });

    page.submit();
    expect(page.loginError()).not.toBeNull();

    page.submit();
    expect(page.loginError()).toBeNull();
    expect(authApi.login).toHaveBeenCalledTimes(2);
  });

  it('should expose accessible form semantics and autocomplete hints', () => {
    const element: HTMLElement = fixture.nativeElement;

    expect(element.querySelector('h1')?.textContent).toContain('Connexion à votre espace');
    expect(element.querySelector('form')).not.toBeNull();
    expect(element.querySelector('input[type="email"]')?.getAttribute('autocomplete')).toBe(
      'email',
    );
    expect(element.querySelector('input[type="password"]')?.getAttribute('autocomplete')).toBe(
      'current-password',
    );
    expect(element.querySelector('button[type="submit"]')).not.toBeNull();
  });

  it('renders the login form naturally in every supported language', async () => {
    const transloco = TestBed.inject(TranslocoService);
    const expected = {
      fr: ['Connexion à votre espace', 'Adresse e-mail', "L'adresse e-mail est requise.", 'Le mot de passe est requis.', 'Adresse e-mail ou mot de passe incorrect.', 'CONNEXION…'],
      de: ['Bei Ihrem Konto anmelden', 'E-Mail-Adresse', 'Die E-Mail-Adresse ist erforderlich.', 'Das Passwort ist erforderlich.', 'E-Mail-Adresse oder Passwort ist falsch.', 'ANMELDUNG…'],
      it: ['Accedi al vostro account', 'Indirizzo e-mail', "L'indirizzo e-mail è obbligatorio.", 'La password è obbligatoria.', 'Indirizzo e-mail o password non corretti.', 'ACCESSO…'],
      en: ['Sign in to your account', 'Email address', 'Email address is required.', 'Password is required.', 'Incorrect email address or password.', 'SIGNING IN…'],
    } as const;
    page.loginForm.reset();
    page.loginForm.markAllAsTouched();
    page.loginError.set('auth.feedback.invalidCredentials');
    page.isSubmitting.set(true);
    for (const [language, labels] of Object.entries(expected)) {
      await firstValueFrom(transloco.load(language));
      transloco.setActiveLang(language);
      fixture.detectChanges();
      for (const label of labels) expect(fixture.nativeElement.textContent).withContext(language).toContain(label);
      expect(fixture.nativeElement.textContent).withContext(language).not.toContain('auth.');
    }
  });
});
