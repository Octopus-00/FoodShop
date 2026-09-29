import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminUserDetail } from '../../data-access/admin-users-api.models';
import { AdminUserDetailPage } from './admin-user-detail';

// Pending mutation Subjects keep the form in flight long enough to verify duplicate-submit protection, focus and optimistic-concurrency recovery.
describe('AdminUserDetailPage', () => {
  let api: jasmine.SpyObj<AdminUsersApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminUsersApiService', ['getUser', 'updateUser', 'activateUser', 'deactivateUser', 'resendPasswordInvitation', 'sendPasswordReset']);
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
    expect(fixture.nativeElement.querySelector('.eyebrow')?.textContent?.trim()).toBe('UTILISATEURS');
    expect(fixture.nativeElement.querySelector('.person-name')?.textContent).toContain('Alice Exemple');
    expect(fixture.nativeElement.querySelector('.status-badge')?.textContent?.trim()).toBe('Actif');
    expect([...fixture.nativeElement.querySelectorAll('fieldset legend')].map((legend: HTMLElement) => legend.textContent?.trim()))
      .toEqual(['Compte', 'Identité', 'Coordonnées']);
    expect([...fixture.nativeElement.querySelectorAll('.account-actions h2')].map((heading: HTMLElement) => heading.textContent?.trim()))
      .toEqual(['Accès au compte', 'État du compte']);
    expect(fixture.nativeElement.querySelector('.back-link')?.getAttribute('href')).toBe('/admin/users');
  });

  it('does not invent a company or employee affiliation in the detail', () => {
    api.getUser.and.returnValue(of({ ...user(), customerType: 'COMPANY' }));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.identity')?.textContent).toContain('Entreprise');
    expect(fixture.nativeElement.querySelector('.identity')?.textContent).not.toContain('Société');
    expect(fixture.nativeElement.querySelector('[formcontrolname="company"]')).toBeNull();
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

  it('shows an expired invitation and keeps explicit resend available after an email change', () => {
    api.getUser.and.returnValue(of(user()));
    api.updateUser.and.returnValue(of({
      ...user(),
      email: 'new-user@example.invalid',
      updatedAt: '2026-09-09T11:00:00Z',
      invitationStatus: 'EXPIRED',
    }));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    fixture.componentInstance.form.controls.email.setValue('new-user@example.invalid');
    fixture.componentInstance.submit(); fixture.detectChanges();
    expect(fixture.componentInstance.message()).toBe('Utilisateur mis à jour.');
    expect(fixture.nativeElement.textContent).toContain('Expirée');
    expect(fixture.nativeElement.textContent).toContain("Renvoyer l'invitation");
    expect(api.resendPasswordInvitation).not.toHaveBeenCalled();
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

  it('confirms deactivation, sends the authoritative version once, then reloads', () => {
    api.getUser.and.returnValues(of(user()), of({ ...user(), active: false, updatedAt: '2026-09-09T11:00:00Z' }));
    const pending = new Subject<void>(); api.deactivateUser.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.requestDeactivation(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Confirmer la désactivation');
    page.deactivate(); page.deactivate();
    expect(api.deactivateUser).toHaveBeenCalledOnceWith('9007199254740993', '2026-09-09T10:00:00.123456Z');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(api.getUser).toHaveBeenCalledTimes(2);
    expect(page.user()?.active).toBeFalse();
    expect(page.message()).toBe('Utilisateur désactivé.');
  });

  it('warns before deactivating a Company main account', () => {
    api.getUser.and.returnValue(of({ ...user(), customerType: 'COMPANY' }));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    fixture.componentInstance.requestDeactivation(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("compte principal de cette entreprise");
    expect(api.deactivateUser).not.toHaveBeenCalled();
  });

  it('closes the confirmation with Escape and restores focus to its trigger', fakeAsync(() => {
    api.getUser.and.returnValue(of(user()));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('.activation > button') as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    tick();
    expect(document.activeElement).toBe(dialog.querySelector('.confirmation-actions button'));
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges(); tick();
    expect(fixture.nativeElement.querySelector('[role="alertdialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
    expect(api.deactivateUser).not.toHaveBeenCalled();
  }));

  it('keeps the deactivation confirmation open when its backdrop is clicked', () => {
    api.getUser.and.returnValue(of(user()));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    fixture.componentInstance.requestDeactivation(); fixture.detectChanges();
    fixture.nativeElement.querySelector('.dialog-backdrop').dispatchEvent(new MouseEvent('click', { bubbles: true }));
    expect(fixture.nativeElement.querySelector('[role="alertdialog"]')).not.toBeNull();
    expect(api.deactivateUser).not.toHaveBeenCalled();
  });

  it('reactivates once, reloads, and never attempts to reuse a session', () => {
    api.getUser.and.returnValues(of({ ...user(), active: false }), of({ ...user(), updatedAt: '2026-09-09T11:00:00Z' }));
    const pending = new Subject<void>(); api.activateUser.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.activate(); page.activate();
    expect(api.activateUser).toHaveBeenCalledOnceWith('9007199254740993', '2026-09-09T10:00:00.123456Z');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(api.getUser).toHaveBeenCalledTimes(2);
    expect(page.user()?.active).toBeTrue();
  });

  it('reloads stale state and maps controlled transition failures', () => {
    api.getUser.and.returnValues(of(user()), of({ ...user(), updatedAt: '2026-09-09T11:00:00Z' }));
    api.deactivateUser.and.returnValue(throwError(() => ({ status: 409, error: { error: { code: 'stale_user' } } })));
    const staleFixture = TestBed.createComponent(AdminUserDetailPage); staleFixture.detectChanges();
    staleFixture.componentInstance.requestDeactivation(); staleFixture.componentInstance.deactivate(); staleFixture.detectChanges();
    expect(api.getUser).toHaveBeenCalledTimes(2);
    expect(staleFixture.componentInstance.message()).toContain('rechargées');

    for (const test of [
      { code: 'cannot_deactivate_self', message: 'propre compte' },
      { code: 'last_active_admin', message: 'dernier administrateur actif' },
      { code: 'already_inactive', message: 'déjà inactif' },
      { code: 'internal_error', message: "Impossible de modifier l'état" },
    ]) {
      api.getUser.and.returnValue(of(user()));
      api.deactivateUser.and.returnValue(throwError(() => ({ status: 409, error: { error: { code: test.code } } })));
      const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
      fixture.componentInstance.requestDeactivation(); fixture.componentInstance.deactivate();
      expect(fixture.componentInstance.error()).toContain(test.message);
    }
  });

  it('shows credential state and resends an invitation once', () => {
    api.getUser.and.returnValues(of(user()), of({ ...user(), invitationStatus: 'PENDING' }));
    const pending = new Subject<void>();
    api.resendPasswordInvitation.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminUserDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Non défini');
    expect(fixture.nativeElement.textContent).toContain('En attente');
    fixture.componentInstance.sendPasswordLink();
    fixture.componentInstance.sendPasswordLink();
    expect(api.resendPasswordInvitation).toHaveBeenCalledOnceWith('9007199254740993');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(fixture.componentInstance.message()).toBe('Invitation envoyée.');
  });

  it('resends an expired invitation once for an active Admin and reloads its status', () => {
    const admin = { ...user(), role: 'ADMIN' as const, invitationStatus: 'EXPIRED' as const };
    api.getUser.and.returnValues(of(admin), of({ ...admin, invitationStatus: 'PENDING' }));
    const pending = new Subject<void>();
    api.resendPasswordInvitation.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Expirée');
    expect(fixture.nativeElement.textContent).toContain("Renvoyer l'invitation");
    fixture.componentInstance.sendPasswordLink();
    fixture.componentInstance.sendPasswordLink();
    expect(api.resendPasswordInvitation).toHaveBeenCalledOnceWith('9007199254740993');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(fixture.componentInstance.message()).toBe('Invitation envoyée.');
    expect(fixture.componentInstance.user()?.invitationStatus).toBe('PENDING');
  });

  it('offers invitation but not assisted reset according to an Admin credential state', () => {
    api.getUser.and.returnValue(of({ ...user(), role: 'ADMIN', invitationStatus: 'PENDING' }));
    const invitationFixture = TestBed.createComponent(AdminUserDetailPage); invitationFixture.detectChanges();
    expect(invitationFixture.nativeElement.textContent).toContain("Renvoyer l'invitation");
    expect(invitationFixture.nativeElement.textContent).not.toContain('Envoyer une réinitialisation');

    api.getUser.and.returnValue(of({ ...user(), role: 'ADMIN', passwordSet: true, invitationStatus: 'NONE' }));
    const resetFixture = TestBed.createComponent(AdminUserDetailPage); resetFixture.detectChanges();
    expect(resetFixture.nativeElement.textContent).not.toContain("Renvoyer l'invitation");
    expect(resetFixture.nativeElement.textContent).not.toContain('Envoyer une réinitialisation');
    resetFixture.componentInstance.sendPasswordLink();
    expect(api.sendPasswordReset).not.toHaveBeenCalled();
  });

  it('requires reactivation before resending an Admin invitation', () => {
    api.getUser.and.returnValue(of({ ...user(), role: 'ADMIN', active: false, invitationStatus: 'EXPIRED' }));
    const fixture = TestBed.createComponent(AdminUserDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("Réactivez d'abord ce compte");
    expect(fixture.nativeElement.textContent).not.toContain("Renvoyer l'invitation");
    fixture.componentInstance.sendPasswordLink();
    expect(api.resendPasswordInvitation).not.toHaveBeenCalled();
  });

  it('sends reset for a password-set non-Admin user and hides assisted actions for inactive targets', () => {
    api.getUser.and.returnValue(of({ ...user(), passwordSet: true, invitationStatus: 'NONE' }));
    api.sendPasswordReset.and.returnValue(of(undefined));
    const fixture = TestBed.createComponent(AdminUserDetailPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Défini');
    fixture.componentInstance.sendPasswordLink();
    expect(api.sendPasswordReset).toHaveBeenCalledOnceWith('9007199254740993');
    expect(fixture.componentInstance.message()).toBe('Lien de réinitialisation envoyé.');

    api.getUser.and.returnValue(of({ ...user(), active: false }));
    const restrictedFixture = TestBed.createComponent(AdminUserDetailPage);
    restrictedFixture.detectChanges();
    expect(restrictedFixture.nativeElement.textContent).not.toContain("Renvoyer l'invitation");
    expect(restrictedFixture.nativeElement.textContent).not.toContain('Envoyer une réinitialisation');
  });

  it('maps password invitation failures without exposing internals', () => {
    for (const test of [
      { failure: { status: 503, error: { error: { code: 'mail_delivery_failed' } } }, message: "l'email n'a pas pu être envoyé" },
      { failure: { status: 409, error: { error: { code: 'invalid_credential_state' } } }, message: "L'état du compte ne permet pas cette action" },
      { failure: { status: 403, error: { error: { code: 'forbidden' } } }, message: "Impossible d'envoyer le lien sécurisé" },
      { failure: { status: 500 }, message: "Impossible d'envoyer le lien sécurisé" },
    ]) {
      api.getUser.and.returnValue(of(user()));
      api.resendPasswordInvitation.and.returnValue(throwError(() => test.failure));
      const fixture = TestBed.createComponent(AdminUserDetailPage);
      fixture.detectChanges();
      fixture.componentInstance.sendPasswordLink();
      expect(fixture.componentInstance.error()).toContain(test.message);
    }
  });
});

function user(): AdminUserDetail {
  return { id: '9007199254740993', customerNumber: null, email: 'user@example.invalid', firstName: 'Alice',
    lastName: 'Exemple', phone: null, customerType: 'INDIVIDUAL', role: 'USER', address: 'Rue Exemple 1',
    postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: true,
    createdAt: '2026-09-08T12:00:00Z', updatedAt: '2026-09-09T10:00:00.123456Z',
    passwordSet: false, invitationStatus: 'PENDING' };
}
