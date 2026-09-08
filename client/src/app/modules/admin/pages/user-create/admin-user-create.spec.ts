import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminCreatedUser } from '../../data-access/admin-users-api.models';
import { AdminUserCreatePage } from './admin-user-create';

describe('AdminUserCreatePage', () => {
  let api: jasmine.SpyObj<AdminUsersApiService>;
  let router: Router;

  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminUsersApiService', ['createUser']);
    await TestBed.configureTestingModule({ imports: [AdminUserCreatePage], providers: [provideRouter([]), { provide: AdminUsersApiService, useValue: api }] }).compileComponents();
    router = TestBed.inject(Router);
  });

  it('offers only Individual, Employee and Admin account roles', () => {
    const fixture = TestBed.createComponent(AdminUserCreatePage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const label of ['Client particulier', 'Employé', 'Administrateur']) expect(text).toContain(label);
    expect(text).not.toContain('Compte principal Company');
    expect(fixture.nativeElement.querySelector('[formcontrolname="customerType"]')).toBeNull();
  });

  it('requires a complete address only for the Individual customer role', () => {
    const fixture = TestBed.createComponent(AdminUserCreatePage);
    const page = fixture.componentInstance;
    fillIdentity(page);
    expect(page.form.invalid).toBeTrue();
    page.form.controls.role.setValue('EMPLOYEE');
    expect(page.form.valid).toBeTrue();
    page.form.controls.role.setValue('ADMIN');
    page.form.controls.address.setValue('Rue partielle');
    expect(page.form.valid).toBeTrue();
    page.form.controls.role.setValue('USER');
    fillAddress(page);
    expect(page.form.valid).toBeTrue();
  });

  it('validates names, email and exact password length rules', () => {
    const page = TestBed.createComponent(AdminUserCreatePage).componentInstance;
    fillValid(page);
    page.form.controls.firstName.setValue('   ');
    expect(page.form.controls.firstName.invalid).toBeTrue();
    page.form.controls.firstName.setValue('Alice');
    page.form.controls.email.setValue(' user@example.invalid ');
    expect(page.form.controls.email.invalid).toBeTrue();
    page.form.controls.email.setValue('user@example.invalid');
    page.form.controls.password.setValue('123456789');
    expect(page.form.controls.password.invalid).toBeTrue();
    page.form.controls.password.setValue('éééééééééé');
    expect(page.form.controls.password.valid).toBeTrue();
  });

  it('submits an exact body once and uses the canonical server email on success', () => {
    const pending = new Subject<AdminCreatedUser>();
    api.createUser.and.returnValue(pending);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const page = TestBed.createComponent(AdminUserCreatePage).componentInstance;
    fillValid(page);
    page.form.controls.email.setValue('User@Example.INVALID');
    page.submit();
    page.submit();
    expect(api.createUser).toHaveBeenCalledTimes(1);
    const body = api.createUser.calls.mostRecent().args[0];
    expect(body.customer_type).toBe('INDIVIDUAL');
    expect(body.role).toBe('USER');
    expect(body.customer_number).toBeNull();
    expect(Object.keys(body)).not.toContain('active');
    expect(Object.keys(body)).not.toContain('company_id');
    pending.next(createdUser());
    expect(page.form.controls.password.value).toBe('');
    expect(navigate).toHaveBeenCalledWith('/admin/users', { state: { userCreated: true, createdEmail: 'user@example.invalid' } });
  });

  it('clears only the password after controlled and generic server failures', () => {
    for (const test of [
      { code: 'email_already_exists', message: 'Cet email est déjà utilisé.' },
      { code: 'customer_number_already_exists', message: 'Ce numéro client est déjà utilisé.' },
      { code: 'internal_error', message: "Impossible de créer l'utilisateur." },
    ]) {
      api.createUser.and.returnValue(throwError(() => ({ status: test.code === 'internal_error' ? 500 : 409, error: { error: { code: test.code } } })));
      const page = TestBed.createComponent(AdminUserCreatePage).componentInstance;
      fillValid(page);
      page.submit();
      expect(page.error()).toBe(test.message);
      expect(page.form.controls.password.value).toBe('');
      expect(page.form.controls.email.value).toBe('user@example.invalid');
      expect(page.saving()).toBeFalse();
    }
  });

  it('focuses the first invalid field', fakeAsync(() => {
    const fixture = TestBed.createComponent(AdminUserCreatePage);
    fixture.detectChanges();
    fixture.componentInstance.submit();
    fixture.detectChanges();
    tick();
    expect(document.activeElement?.id).toBe('first-name');
  }));
});

function fillIdentity(page: AdminUserCreatePage): void {
  page.form.patchValue({ firstName: 'Alice', lastName: 'Exemple', email: 'user@example.invalid', password: '1234567890' });
}

function fillAddress(page: AdminUserCreatePage): void {
  page.form.patchValue({ address: 'Rue Exemple 1', postalCode: '1000', locality: 'Lausanne', country: 'Suisse' });
}

function fillValid(page: AdminUserCreatePage): void { fillIdentity(page); fillAddress(page); }

function createdUser(): AdminCreatedUser {
  return { id: '9007199254740993', customerNumber: null, email: 'user@example.invalid', firstName: 'Alice', lastName: 'Exemple', phone: null, customerType: 'INDIVIDUAL', role: 'USER', address: 'Rue Exemple 1', postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: true, createdAt: new Date(), updatedAt: new Date() };
}
