import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { ForgotPasswordPage } from './forgot-password';

describe('ForgotPasswordPage', () => {
  let api: jasmine.SpyObj<AuthApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj('AuthApiService', ['forgotPassword']);
    await TestBed.configureTestingModule({
      imports: [ForgotPasswordPage],
      providers: [provideRouter([]), { provide: AuthApiService, useValue: api }],
    }).compileComponents();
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
});
