import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideTransloco, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom, of, Subject, throwError } from 'rxjs';
import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { ForgotPasswordPage } from './forgot-password';

describe('ForgotPasswordPage', () => {
  let api: jasmine.SpyObj<AuthApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj('AuthApiService', ['forgotPassword']);
    await TestBed.configureTestingModule({
      imports: [ForgotPasswordPage],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: AuthApiService, useValue: api },
      ],
    }).compileComponents();
    const transloco = TestBed.inject(TranslocoService);
    await firstValueFrom(transloco.load('fr'));
    transloco.setActiveLang('fr');
  });

  it('validates email locally without an HTTP request', () => {
    const fixture = TestBed.createComponent(ForgotPasswordPage);
    fixture.detectChanges();
    fixture.componentInstance.form.controls.email.setValue('invalid');
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(api.forgotPassword).not.toHaveBeenCalled();
    expect(fixture.nativeElement.textContent).toContain('adresse e-mail valide');
  });

  it('blocks duplicate submission and displays the opaque success message', () => {
    const response = new Subject<string>();
    api.forgotPassword.and.returnValue(response);
    const fixture = TestBed.createComponent(ForgotPasswordPage);
    fixture.detectChanges();
    fixture.componentInstance.form.controls.email.setValue('known@example.invalid');
    fixture.componentInstance.submit();
    fixture.componentInstance.submit();
    expect(api.forgotPassword).toHaveBeenCalledOnceWith({ email: 'known@example.invalid' });
    response.next('Si un compte correspond à cette adresse, un lien a été envoyé.');
    response.complete();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Si un compte correspond à cette adresse');
  });

  it('keeps a rate-limited response neutral and allows retry after a network error', () => {
    api.forgotPassword.and.returnValues(
      throwError(() => new HttpErrorResponse({ status: 429 })),
      throwError(() => new HttpErrorResponse({ status: 0 })),
      of('Si un compte correspond à cette adresse, un lien a été envoyé.'),
    );
    const fixture = TestBed.createComponent(ForgotPasswordPage);
    fixture.detectChanges();
    fixture.componentInstance.form.controls.email.setValue('user@example.invalid');
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Si un compte correspond');
    fixture.componentInstance.submit();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("Impossible d'envoyer");
    fixture.componentInstance.submit();
    expect(api.forgotPassword).toHaveBeenCalledTimes(3);
  });

  it('renders form, success and errors in all four languages', async () => {
    const transloco = TestBed.inject(TranslocoService);
    const expected = {
      fr: ['Mot de passe oublié', 'Saisissez une adresse e-mail valide.', 'Si un compte correspond', "Impossible d'envoyer", 'ENVOI…'],
      de: ['Passwort vergessen', 'Geben Sie eine gültige E-Mail-Adresse ein.', 'Wenn ein Konto', 'Der Link konnte nicht gesendet werden.', 'VERSAND…'],
      it: ['Password dimenticata', 'Inserite un indirizzo e-mail valido.', 'È stato inviato un link', 'Non è stato possibile inviare il link.', 'INVIO…'],
      en: ['Forgot your password?', 'Enter a valid email address.', 'If an account matches', 'The link could not be sent.', 'SENDING…'],
    } as const;
    const fixture = TestBed.createComponent(ForgotPasswordPage);
    const page = fixture.componentInstance;
    page.form.controls.email.markAsTouched();
    page.message.set('auth.forgotPassword.success');
    page.error.set('auth.forgotPassword.error');
    page.submitting.set(true);
    for (const [language, labels] of Object.entries(expected)) {
      await firstValueFrom(transloco.load(language));
      transloco.setActiveLang(language);
      fixture.detectChanges();
      for (const label of labels) expect(fixture.nativeElement.textContent).withContext(language).toContain(label);
      expect(fixture.nativeElement.textContent).withContext(language).not.toContain('auth.');
    }
  });
});
