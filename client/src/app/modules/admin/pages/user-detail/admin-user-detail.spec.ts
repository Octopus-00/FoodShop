import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminUserDetail } from '../../data-access/admin-users-api.models';
import { AdminUserDetailPage } from './admin-user-detail';

describe('AdminUserDetailPage', () => {
  let api: jasmine.SpyObj<AdminUsersApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminUsersApiService', ['getUser', 'updateUser']);
    await TestBed.configureTestingModule({
      imports: [AdminUserDetailPage],
      providers: [provideRouter([]), { provide: AdminUsersApiService, useValue: api }, {
        provide: ActivatedRoute, useValue: { snapshot: { paramMap: convertToParamMap({ id: '9007199254740993' }) } },
      }],
    }).compileComponents();
  });

  it('shows loading then the safe readonly identity and editable fields', () => {
    const pending = new Subject<AdminUserDetail>(); api.getUser.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("Chargement de l'utilisateur");
    pending.next(user()); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const value of ['Client', 'Particulier', 'Actif', 'Enregistrer']) expect(text).toContain(value);
    for (const control of ['role', 'customerType', 'active', 'password']) expect(fixture.nativeElement.querySelector(`[formcontrolname="${control}"]`)).toBeNull();
  });

  it('renders not found and retries a technical load error', () => {
    api.getUser.and.returnValues(throwError(() => ({ status: 500 })), of(user()));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("Impossible de charger l'utilisateur");
    fixture.componentInstance.load(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Enregistrer');
    expect(api.getUser).toHaveBeenCalledTimes(2);
  });

  it('shows a controlled not-found state', () => {
    api.getUser.and.returnValue(throwError(() => ({ status: 404 })));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Utilisateur introuvable.');
  });

  it('requires a complete address only for an Individual customer', () => {
    api.getUser.and.returnValue(of(user()));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.form.controls.address.setValue('');
    expect(page.form.invalid).toBeTrue();
    page.user.set({ ...user(), role: 'EMPLOYEE', address: null, postalCode: null, locality: null, country: null });
    fixture.detectChanges();
    for (const control of [page.form.controls.address, page.form.controls.postalCode, page.form.controls.locality, page.form.controls.country]) {
      control.updateValueAndValidity();
    }
    expect(page.form.controls.address.valid).toBeTrue();
  });

  it('submits once with the exact expected timestamp and adopts the server response', () => {
    api.getUser.and.returnValue(of(user()));
    const pending = new Subject<AdminUserDetail>(); api.updateUser.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.form.patchValue({ email: 'User@Example.INVALID', firstName: ' Alice ', phone: '   ' });
    page.submit(); page.submit();
    expect(api.updateUser).toHaveBeenCalledTimes(1);
    expect(api.updateUser.calls.mostRecent().args[1].expected_updated_at).toBe('2026-09-09T10:00:00.123456Z');
    expect(api.updateUser.calls.mostRecent().args[1].phone).toBeNull();
    pending.next({ ...user(), firstName: 'Alice', email: 'user@example.invalid', updatedAt: '2026-09-09T11:00:00Z' });
    fixture.detectChanges();
    expect(page.message()).toBe('Utilisateur mis à jour.');
    expect(page.form.controls.email.value).toBe('user@example.invalid');
  });

  it('reloads authoritative state after stale without resubmitting', () => {
    api.getUser.and.returnValues(of(user()), of({ ...user(), firstName: 'Serveur', updatedAt: '2026-09-09T11:00:00Z' }));
    api.updateUser.and.returnValue(throwError(() => ({ status: 409, error: { error: { code: 'stale_user' } } })));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    fixture.componentInstance.submit(); fixture.detectChanges();
    expect(api.updateUser).toHaveBeenCalledTimes(1);
    expect(api.getUser).toHaveBeenCalledTimes(2);
    expect(fixture.componentInstance.form.controls.firstName.value).toBe('Serveur');
    expect(fixture.componentInstance.message()).toContain('rechargées');
  });

  it('keeps entered data for duplicate and generic failures', () => {
    for (const test of [
      { code: 'email_already_exists', message: 'Cet email est déjà utilisé.' },
      { code: 'customer_number_already_exists', message: 'Ce numéro client est déjà utilisé.' },
      { code: 'internal_error', message: "Impossible de mettre à jour l'utilisateur." },
    ]) {
      api.getUser.and.returnValue(of(user()));
      api.updateUser.and.returnValue(throwError(() => ({ status: 409, error: { error: { code: test.code } } })));
      const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
      fixture.componentInstance.form.controls.firstName.setValue('Saisie'); fixture.componentInstance.submit();
      expect(fixture.componentInstance.error()).toBe(test.message);
      expect(fixture.componentInstance.form.controls.firstName.value).toBe('Saisie');
    }
  });
});

function user(): AdminUserDetail {
  return { id: '9007199254740993', customerNumber: null, email: 'user@example.invalid', firstName: 'Alice',
    lastName: 'Exemple', phone: null, customerType: 'INDIVIDUAL', role: 'USER', address: 'Rue Exemple 1',
    postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: true,
    createdAt: '2026-09-08T12:00:00Z', updatedAt: '2026-09-09T10:00:00.123456Z' };
}
