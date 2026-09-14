import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { PasswordTokenFragmentService } from '../../../../core/auth/password-token-fragment.service';
import { PasswordPage } from './password';

describe('PasswordPage', () => {
  for (const mode of ['set', 'reset'] as const) {
    describe(mode, () => {
      let api: jasmine.SpyObj<AuthApiService>;
      let fragments: jasmine.SpyObj<PasswordTokenFragmentService>;

      beforeEach(async () => {
        api = jasmine.createSpyObj('AuthApiService', ['setPassword', 'resetPassword']);
        fragments = jasmine.createSpyObj('PasswordTokenFragmentService', ['consume']);
        fragments.consume.and.returnValue('memory-token');
        await TestBed.configureTestingModule({
          imports: [PasswordPage],
          providers: [
            provideRouter([]),
            { provide: AuthApiService, useValue: api },
            { provide: PasswordTokenFragmentService, useValue: fragments },
            { provide: ActivatedRoute, useValue: { snapshot: { data: { mode } } } },
          ],
        }).compileComponents();
      });

      it('keeps the token in memory and never writes browser storage', () => {
        const local = spyOn(Storage.prototype, 'setItem');
        TestBed.createComponent(PasswordPage).detectChanges();
        expect(fragments.consume).toHaveBeenCalledTimes(1);
        expect(local).not.toHaveBeenCalled();
      });

      it('rejects 7 runes, accepts 8 Unicode runes, and rejects more than 1024 UTF-8 bytes', () => {
        const fixture = TestBed.createComponent(PasswordPage);
        fixture.detectChanges();
        const page = fixture.componentInstance;
        page.form.patchValue({ password: '1234567', confirmation: '1234567' });
        page.submit();
        expect(api.setPassword).not.toHaveBeenCalled();
        expect(api.resetPassword).not.toHaveBeenCalled();
        page.form.patchValue({ password: '😀'.repeat(8), confirmation: '😀'.repeat(8) });
        expect(page.form.valid).toBeTrue();
        page.form.patchValue({ password: `${'é'.repeat(512)}a`, confirmation: `${'é'.repeat(512)}a` });
        expect(page.form.invalid).toBeTrue();
      });

      it('rejects mismatched confirmation without sending it', () => {
        const fixture = TestBed.createComponent(PasswordPage);
        fixture.detectChanges();
        fixture.componentInstance.form.patchValue({ password: '12345678', confirmation: 'abcdefgh' });
        fixture.componentInstance.submit();
        expect(api.setPassword).not.toHaveBeenCalled();
        expect(api.resetPassword).not.toHaveBeenCalled();
      });

      it('submits once, clears the token, and shows the mode-specific success', () => {
        const response = new Subject<void>();
        api.setPassword.and.returnValue(response);
        api.resetPassword.and.returnValue(response);
        const fixture = TestBed.createComponent(PasswordPage);
        fixture.detectChanges();
        const page = fixture.componentInstance;
        page.form.patchValue({ password: '12345678', confirmation: '12345678' });
        page.submit();
        page.submit();
        const method = mode === 'set' ? api.setPassword : api.resetPassword;
        expect(method).toHaveBeenCalledOnceWith({ token: 'memory-token', password: '12345678' });
        response.next();
        response.complete();
        fixture.detectChanges();
        expect(page.hasToken()).toBeFalse();
        expect(fixture.nativeElement.textContent).toContain(mode === 'set' ? 'a été défini' : 'a été réinitialisé');
        expect(fixture.nativeElement.textContent).toContain('Se connecter');
      });

      it('maps invalid tokens opaquely', () => {
        const method = mode === 'set' ? api.setPassword : api.resetPassword;
        method.and.returnValue(throwError(() => new HttpErrorResponse({ status: 400, error: { error: { code: 'invalid_or_expired_token' } } })));
        const invalidFixture = TestBed.createComponent(PasswordPage);
        invalidFixture.detectChanges();
        invalidFixture.componentInstance.form.patchValue({ password: '12345678', confirmation: '12345678' });
        invalidFixture.componentInstance.submit();
        invalidFixture.detectChanges();
        expect(invalidFixture.nativeElement.textContent).toContain('invalide ou a expiré');
        expect(invalidFixture.componentInstance.hasToken()).toBeFalse();
      });

      it('preserves the in-memory token for a manual retry after a network error', () => {
        const method = mode === 'set' ? api.setPassword : api.resetPassword;
        method.and.returnValues(throwError(() => new HttpErrorResponse({ status: 0 })), of(undefined));
        const fixture = TestBed.createComponent(PasswordPage);
        fixture.detectChanges();
        const page = fixture.componentInstance;
        page.form.patchValue({ password: '12345678', confirmation: '12345678' });
        page.submit();
        fixture.detectChanges();
        expect(fixture.nativeElement.textContent).toContain('momentanément indisponible');
        expect(page.hasToken()).toBeTrue();
        page.submit();
        expect(method).toHaveBeenCalledTimes(2);
      });

      it('shows an opaque error and disables submission when the fragment has no token', () => {
        fragments.consume.and.returnValue(null);
        const fixture = TestBed.createComponent(PasswordPage);
        fixture.detectChanges();
        expect(fixture.nativeElement.textContent).toContain('invalide ou a expiré');
        expect((fixture.nativeElement.querySelector('button[type="submit"]') as HTMLButtonElement).disabled).toBeTrue();
      });
    });
  }
});
