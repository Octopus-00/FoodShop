import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompanyDetail } from '../../data-access/admin-companies-api.models';
import { AdminCompanyPackagingApiService } from '../../data-access/admin-company-packaging-api.service';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminCompanyDetailPage } from './admin-company-detail';

// Three collaborating service doubles isolate the Company, employee and packaging projections while preserving their optimistic-concurrency boundaries.
describe('AdminCompanyDetailPage', () => {
  let api: jasmine.SpyObj<AdminCompaniesApiService>;
  let usersApi: jasmine.SpyObj<AdminUsersApiService>;
  let packagingApi: jasmine.SpyObj<AdminCompanyPackagingApiService>;
  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminCompaniesApiService', ['getCompany', 'updateCompany', 'activateCompany', 'deactivateCompany', 'listCompanyEmployees', 'associateCompanyEmployee', 'activateCompanyEmployee', 'deactivateCompanyEmployee']);
    usersApi = jasmine.createSpyObj('AdminUsersApiService', ['list']);
    packagingApi = jasmine.createSpyObj('AdminCompanyPackagingApiService', ['getBalance', 'getMovements', 'createMovement']);
    api.listCompanyEmployees.and.returnValue(of([]));
    packagingApi.getBalance.and.returnValue(of([])); packagingApi.getMovements.and.returnValue(of([]));
    await TestBed.configureTestingModule({ imports: [AdminCompanyDetailPage], providers: [provideRouter([]), { provide: AdminCompaniesApiService, useValue: api }, { provide: AdminUsersApiService, useValue: usersApi }, { provide: AdminCompanyPackagingApiService, useValue: packagingApi }, { provide: ActivatedRoute, useValue: { snapshot: { paramMap: convertToParamMap({ id: '9007199254740993' }) } } }] }).compileComponents();
  });

  it('shows distinct Company and read-only main-account states with a User link', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const value of ['SOCIÉTÉS', 'Company', 'Société inactive', 'Compte principal', 'Compte actif', 'login@example.invalid', 'CLIENT-1', 'Voir le compte principal']) expect(text).toContain(value);
    expect(fixture.nativeElement.querySelector('h1')?.textContent?.trim()).toBe('Company');
    expect(fixture.nativeElement.querySelector('.page-header .status-badge')?.textContent?.trim()).toBe('Société inactive');
    expect(fixture.nativeElement.querySelector('.account-status')?.textContent?.trim()).toBe('Compte actif');
    expect(fixture.nativeElement.querySelector('a[href="/admin/users/9223372036854775807"]')).not.toBeNull();
    for (const field of ['mainAccountUserId', 'customerNumber', 'loginEmail', 'active', 'companyNumber']) expect(fixture.nativeElement.querySelector(`[formcontrolname="${field}"]`)).toBeNull();
  });

  it('keeps Company and main-account statuses independent', () => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true, mainAccount: { ...companyFixture().mainAccount, active: false } }));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.page-header .status-badge')?.textContent?.trim()).toBe('Société active');
    expect(fixture.nativeElement.querySelector('.account-status')?.textContent?.trim()).toBe('Compte inactif');
  });

  it('sends only Company fields and exact expected_updated_at, then adopts the response', () => {
    const current = companyFixture(), pending = new Subject<AdminCompanyDetail>();
    api.getCompany.and.returnValue(of(current)); api.updateCompany.and.returnValue(pending);
    const page = TestBed.createComponent(AdminCompanyDetailPage).componentInstance; page.ngOnInit();
    page.form.patchValue({ name: ' New Company ', email: '', phone: ' +41 ', address: ' New Rue ' });
    page.submit(); page.submit();
    expect(api.updateCompany).toHaveBeenCalledTimes(1);
    const [id, body] = api.updateCompany.calls.mostRecent().args;
    expect(id).toBe('9007199254740993'); expect(body.expected_updated_at).toBe('2026-09-09T12:00:00.123456Z');
    expect(body.name).toBe('New Company'); expect(body.email).toBeNull(); expect(body.phone).toBe('+41'); expect(Object.keys(body)).not.toContain('active');
    const updated = { ...current, name: 'Authoritative', updatedAt: '2026-09-09T12:00:01Z' }; pending.next(updated);
    expect(page.company()?.name).toBe('Authoritative'); expect(page.form.controls.name.value).toBe('Authoritative'); expect(page.message()).toBe('Société mise à jour.');
  });

  it('reloads authoritative state after stale_company without replaying the update', () => {
    api.getCompany.and.returnValues(of(companyFixture()), of({ ...companyFixture(), name: 'Reloaded', updatedAt: '2026-09-09T13:00:00Z' }));
    api.updateCompany.and.returnValue(throwError(() => ({ error: { error: { code: 'stale_company' } } })));
    const page = TestBed.createComponent(AdminCompanyDetailPage).componentInstance; page.ngOnInit(); page.submit();
    expect(api.updateCompany).toHaveBeenCalledTimes(1); expect(api.getCompany).toHaveBeenCalledTimes(2);
    expect(page.form.controls.name.value).toBe('Reloaded'); expect(page.message()).toContain('données ont été rechargées');
  });

  it('shows controlled load errors and supports manual retry', () => {
    api.getCompany.and.returnValues(throwError(() => ({ status: 404 })), of(companyFixture()));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Société introuvable.');
    fixture.componentInstance.load(); fixture.detectChanges(); expect(fixture.nativeElement.textContent).toContain('Compte principal');
  });

  it('focuses the first invalid field', fakeAsync(() => {
    api.getCompany.and.returnValue(of(companyFixture()));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges(); fixture.componentInstance.form.controls.name.setValue(' '); fixture.componentInstance.submit(); fixture.detectChanges(); tick();
    expect(document.activeElement?.getAttribute('formcontrolname')).toBe('name');
  }));

  it('confirms deactivation, sends the exact version once, then reloads authoritative state', () => {
    const current = { ...companyFixture(), active: true };
    api.getCompany.and.returnValues(of(current), of({ ...current, active: false, updatedAt: '2026-09-09T13:00:00Z' }));
    const pending = new Subject<void>();
    api.deactivateCompany.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.requestDeactivation(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('ses sessions');
    page.deactivate(); page.deactivate();
    expect(api.deactivateCompany).toHaveBeenCalledOnceWith('9007199254740993', '2026-09-09T12:00:00.123456Z');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(api.getCompany).toHaveBeenCalledTimes(2);
    expect(page.company()?.active).toBeFalse();
    expect(page.message()).toBe('Société désactivée.');
  });

  it('closes deactivation confirmation with Escape and restores trigger focus', fakeAsync(() => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('.company-state > button') as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges(); tick();
    expect(fixture.nativeElement.querySelector('[role="alertdialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
    expect(api.deactivateCompany).not.toHaveBeenCalled();
  }));

  it('focuses Annuler first in the Company deactivation dialog', () => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('.company-state > button') as HTMLButtonElement).click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('.company-dialog') as HTMLElement;
    expect(dialog.querySelector('[cdkFocusInitial]')?.textContent?.trim()).toBe('Annuler');
    expect(document.activeElement).toBe(dialog.querySelector('[cdkFocusInitial]'));
  });

  it('reactivates once and reloads without changing the main account projection', () => {
    const current = companyFixture();
    api.getCompany.and.returnValues(of(current), of({ ...current, active: true, updatedAt: '2026-09-09T13:00:00Z' }));
    const pending = new Subject<void>(); api.activateCompany.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.activate(); page.activate();
    expect(api.activateCompany).toHaveBeenCalledOnceWith('9007199254740993', '2026-09-09T12:00:00.123456Z');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(page.company()?.active).toBeTrue();
    expect(page.company()?.mainAccount).toEqual(current.mainAccount);
  });

  it('reloads stale state and maps controlled transition failures', () => {
    api.getCompany.and.returnValues(of({ ...companyFixture(), active: true }), of({ ...companyFixture(), active: false, updatedAt: '2026-09-09T13:00:00Z' }));
    api.deactivateCompany.and.returnValue(throwError(() => ({ status: 409, error: { error: { code: 'stale_company' } } })));
    const stale = TestBed.createComponent(AdminCompanyDetailPage); stale.detectChanges();
    stale.componentInstance.requestDeactivation(); stale.componentInstance.deactivate();
    expect(api.getCompany).toHaveBeenCalledTimes(2);
    expect(stale.componentInstance.message()).toContain('rechargées');

    for (const test of [
      { code: 'already_inactive', message: 'déjà inactive' },
      { code: 'not_found', message: 'introuvable' },
      { code: 'internal_error', message: "Impossible de modifier l'état" },
    ]) {
      api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
      api.deactivateCompany.and.returnValue(throwError(() => ({ error: { error: { code: test.code } } })));
      const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
      fixture.componentInstance.requestDeactivation(); fixture.componentInstance.deactivate();
      expect(fixture.componentInstance.error()).toContain(test.message);
    }
  });

  it('shows active and inactive associations as distinct account and association states', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    api.listCompanyEmployees.and.returnValue(of([
      association('2', true, false), association('3', false, true),
    ]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const expected of ['Employés associés', '2 employés associés', 'Employee 2', 'Compte Employee : inactif', 'Association à cette société : active', 'Compte Employee : actif', 'Association à cette société : inactive']) expect(text).toContain(expected);
    expect(text).toContain("Désactiver l'association");
    expect(text).toContain("Réactiver l'association");
    expect(text).not.toContain('Supprimer association');
    const list = fixture.nativeElement.querySelector('.employee-list') as HTMLUListElement;
    expect(list.querySelectorAll(':scope > li').length).toBe(2);
    expect(list.querySelector('a[href="/admin/users/2"]')?.textContent?.trim()).toBe("Voir l'utilisateur");
    expect(list.querySelector('a[href="/admin/users/3"]')).not.toBeNull();
    expect(list.querySelectorAll('.employee-states').length).toBe(2);
  });

  it('keeps long Employee names and emails inside structured association rows', () => {
    const longName = 'NomTrèsLong'.repeat(12), longEmail = `${'adresse'.repeat(18)}@example.invalid`;
    const current = association('3', true, true);
    api.getCompany.and.returnValue(of(companyFixture()));
    api.listCompanyEmployees.and.returnValue(of([{ ...current, employee: { ...current.employee, lastName: longName, email: longEmail } }]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const row = fixture.nativeElement.querySelector('.employee-list li') as HTMLElement;
    expect(row.querySelector('.employee-identity')?.textContent).toContain(longName);
    expect(row.querySelector('.employee-identity')?.textContent).toContain(longEmail);
    expect(row.querySelector('.employee-states')?.textContent).toContain('Compte Employee : actif');
    expect(row.querySelector('.employee-actions a[href="/admin/users/3"]')).not.toBeNull();
  });

  it('isolates employee loading failure and retries without disabling the Company form', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    api.listCompanyEmployees.and.returnValues(throwError(() => new Error('private')), of([]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger les employés associés.');
    expect(fixture.nativeElement.querySelector('form')).not.toBeNull();
    fixture.componentInstance.loadEmployees(); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucun employé associé.');
  });

  it('searches only Employees, excludes every existing association and keeps inactive Users selectable', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    api.listCompanyEmployees.and.returnValue(of([association('2', false, true)]));
    usersApi.list.and.returnValue(of({ items: [adminEmployee('2', true), adminEmployee('3', false)], page: 1, limit: 100, total: 2n }));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    fixture.componentInstance.openAssociationDialog(); fixture.detectChanges();
    expect(usersApi.list).toHaveBeenCalledWith({ page: 1, limit: 100, search: '', role: 'EMPLOYEE', customerType: 'INDIVIDUAL', active: '' });
    expect(fixture.componentInstance.employeeCandidates().map((x) => x.id)).toEqual(['3']);
    expect(fixture.nativeElement.textContent).toContain('Compte Employee : inactif');
    expect(fixture.nativeElement.textContent).not.toContain('Créer un utilisateur');
    const dialog = fixture.nativeElement.querySelector('.employee-dialog[role="dialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-describedby')).toBe('associate-employee-description');
    expect(dialog.querySelector('#associate-employee-description')?.textContent).toContain('Company');
    expect(dialog.querySelector('.employee-picker label')?.textContent).toContain('employee-3@example.invalid');
  });

  it('blocks duplicate submit, closes and reloads authoritative associations after success', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    api.listCompanyEmployees.and.returnValues(of([]), of([association('3', true, true)]));
    usersApi.list.and.returnValue(of({ items: [adminEmployee('3', true)], page: 1, limit: 100, total: 1n }));
    const pending = new Subject<ReturnType<typeof association>>(); api.associateCompanyEmployee.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance; page.openAssociationDialog(); page.selectEmployee('3'); page.associateEmployee(); page.associateEmployee();
    expect(api.associateCompanyEmployee).toHaveBeenCalledOnceWith('9007199254740993', '3');
    pending.next(association('3', true, true)); pending.complete(); fixture.detectChanges();
    expect(api.listCompanyEmployees).toHaveBeenCalledTimes(2); expect(page.associationDialog()).toBeFalse(); expect(page.employeeMessage()).toBe('Employé associé.');
  });

  it('maps duplicate and generic association errors without automatic retry', () => {
    api.getCompany.and.returnValue(of(companyFixture())); api.listCompanyEmployees.and.returnValue(of([])); usersApi.list.and.returnValue(of({ items: [adminEmployee('3', true)], page: 1, limit: 100, total: 1n }));
    for (const test of [{ failure: { error: { error: { code: 'association_already_exists' } } }, message: 'déjà associé' }, { failure: new Error('private'), message: "Impossible d'associer" }]) {
      api.associateCompanyEmployee.and.returnValue(throwError(() => test.failure));
      const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges(); const page = fixture.componentInstance;
      page.openAssociationDialog(); page.selectEmployee('3'); page.associateEmployee();
      expect(page.associationError()).toContain(test.message);
    }
    expect(api.associateCompanyEmployee).toHaveBeenCalledTimes(2);
  });

  it('closes the association dialog with Escape and restores focus', fakeAsync(() => {
    api.getCompany.and.returnValue(of(companyFixture())); usersApi.list.and.returnValue(of({ items: [], page: 1, limit: 100, total: 0n }));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); document.body.appendChild(fixture.nativeElement); fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('[aria-labelledby="company-employees-title"] button') as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[aria-labelledby="associate-employee-title"]') as HTMLElement;
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); fixture.detectChanges(); tick();
    expect(fixture.componentInstance.associationDialog()).toBeFalse(); expect(document.activeElement).toBe(trigger);
  }));

  it('confirms permission deactivation, blocks duplicate submit and reloads authoritative state', () => {
    const current = association('3', true, true);
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    api.listCompanyEmployees.and.returnValues(of([current]), of([{ ...current, active: false, updatedAt: '2026-09-09T10:00:01.000001Z' }]));
    const pending = new Subject<void>(); api.deactivateCompanyEmployee.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.requestPermissionDeactivation(current, null); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('ne pourra plus créer de nouvelles commandes');
    expect(fixture.nativeElement.textContent).toContain('historique restera accessible');
    page.deactivatePermission(); page.deactivatePermission();
    expect(api.deactivateCompanyEmployee).toHaveBeenCalledOnceWith('9007199254740993', '3', '2026-09-09T10:00:00.123456Z');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(api.listCompanyEmployees).toHaveBeenCalledTimes(2);
    expect(page.employeeMessage()).toBe('Association désactivée.');
  });

  it('focuses Annuler first in the Employee association deactivation dialog', () => {
    const current = association('3', true, true);
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    api.listCompanyEmployees.and.returnValue(of([current]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    (fixture.nativeElement.querySelector('.employee-actions button') as HTMLButtonElement).click();
    fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('.employee-dialog[role="alertdialog"]') as HTMLElement;
    expect(dialog.getAttribute('aria-describedby')).toBe('deactivate-permission-description');
    expect(dialog.querySelector('[cdkFocusInitial]')?.textContent?.trim()).toBe('Annuler');
    expect(document.activeElement).toBe(dialog.querySelector('[cdkFocusInitial]'));
    expect(api.deactivateCompanyEmployee).not.toHaveBeenCalled();
  });

  it('reactivates an association despite inactive User and Company while preserving exact version', () => {
    const current = association('3', false, false);
    api.getCompany.and.returnValue(of(companyFixture()));
    api.listCompanyEmployees.and.returnValues(of([current]), of([{ ...current, active: true }]));
    const pending = new Subject<void>(); api.activateCompanyEmployee.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('société est inactive');
    expect(fixture.nativeElement.textContent).toContain('compte Employee reste inactif');
    const page = fixture.componentInstance; page.activatePermission(current); page.activatePermission(current);
    expect(api.activateCompanyEmployee).toHaveBeenCalledOnceWith('9007199254740993', '3', '2026-09-09T10:00:00.123456Z');
    pending.next(); pending.complete(); fixture.detectChanges();
    expect(page.employeeMessage()).toBe('Association réactivée.');
  });

  it('reloads stale and already-state permission failures without replaying the mutation', () => {
    for (const test of [
      { code: 'stale_employee_permission', message: 'modifiée entre-temps' },
      { code: 'already_active', message: 'déjà active' },
      { code: 'already_inactive', message: 'déjà inactive' },
    ]) {
      api.activateCompanyEmployee.calls.reset(); api.listCompanyEmployees.calls.reset();
      const current = association('3', false, true);
      api.getCompany.and.returnValue(of(companyFixture()));
      api.listCompanyEmployees.and.returnValues(of([current]), of([current]));
      api.activateCompanyEmployee.and.returnValue(throwError(() => ({ error: { error: { code: test.code } } })));
      const page = TestBed.createComponent(AdminCompanyDetailPage).componentInstance; page.ngOnInit(); page.activatePermission(current);
      expect(api.listCompanyEmployees).toHaveBeenCalledTimes(2);
      expect(api.activateCompanyEmployee).toHaveBeenCalledTimes(1);
      expect(page.employeeMessage()).toContain(test.message);
    }
  });

  it('keeps manual retry available after a generic permission failure', () => {
    const current = association('3', false, true);
    api.getCompany.and.returnValue(of(companyFixture())); api.listCompanyEmployees.and.returnValue(of([current]));
    api.activateCompanyEmployee.and.returnValues(throwError(() => new Error('private')), of(undefined));
    const page = TestBed.createComponent(AdminCompanyDetailPage).componentInstance; page.ngOnInit(); page.activatePermission(current);
    expect(page.permissionMutationError()).toBe('Impossible de modifier cette association.');
    page.activatePermission(current);
    expect(api.activateCompanyEmployee).toHaveBeenCalledTimes(2);
  });

  it('closes permission deactivation with Escape and restores its trigger focus', fakeAsync(() => {
    const current = association('3', true, true);
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true })); api.listCompanyEmployees.and.returnValue(of([current]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); document.body.appendChild(fixture.nativeElement); fixture.detectChanges();
    const trigger = Array.from(fixture.nativeElement.querySelectorAll('.employee-list button')).find((button) => (button as HTMLElement).textContent?.includes('Désactiver')) as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('#deactivate-permission-title')?.closest('[role="alertdialog"]') as HTMLElement;
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); fixture.detectChanges(); tick();
    expect(fixture.componentInstance.permissionDeactivation()).toBeNull(); expect(document.activeElement).toBe(trigger);
    expect(api.deactivateCompanyEmployee).not.toHaveBeenCalled();
  }));

  it('shows exact balances, inactive history and a negative warning', () => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    packagingApi.getBalance.and.returnValue(of([
      { packagingTypeId: '9007199254740993', name: 'IFCO LL', unitValueCents: 320, active: true, sortOrder: 1, balance: 17n },
      { packagingTypeId: '2', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 2, balance: 0n },
      { packagingTypeId: '3', name: 'Palox historique', unitValueCents: 8000, active: false, sortOrder: 3, balance: -1n },
    ]));
    packagingApi.getMovements.and.returnValue(of([{ id: '3', packagingTypeId: '3', packagingTypeName: 'Palox historique', movementType: 'ADJUSTMENT', quantityDelta: -1n, occurredAt: '2026-09-10T08:00:00Z', orderId: null, reason: 'Inventaire', createdByUserId: '7', createdAt: '2026-09-10T08:00:01Z' }]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const expected of ['Emballages consignés', 'Solde net en emballages', 'Valeur indicative', 'CHF 3.20', '+17', '0', 'Type inactif', '-1', 'Solde négatif', 'Ajustement', 'Inventaire', 'Auteur 7']) expect(text).toContain(expected);
    expect(fixture.nativeElement.querySelectorAll('.balance-card').length).toBe(3);
    expect(fixture.nativeElement.querySelector('.balance-card:nth-child(2) .balance')?.textContent?.trim()).toBe('0');
    expect(fixture.nativeElement.querySelector('.movement-list')?.tagName).toBe('OL');
  });

  it('keeps long history data, signed deltas and the real order link', () => {
    const reason = 'Inventaire très détaillé '.repeat(20);
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    packagingApi.getMovements.and.returnValue(of([{
      id: '3', packagingTypeId: '2', packagingTypeName: 'Palox historique', movementType: 'DELIVERY',
      quantityDelta: 9007199254740993n, occurredAt: '2026-09-10T08:00:00Z', orderId: '25', reason,
      createdByUserId: '9223372036854775807', createdAt: '2026-09-10T08:00:01Z',
    }]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const row = fixture.nativeElement.querySelector('.movement-item') as HTMLElement;
    expect(row.textContent).toContain('+9007199254740993');
    expect(row.textContent).toContain(reason);
    expect(row.textContent).toContain('Auteur 9223372036854775807');
    expect(row.querySelector('a[href="/admin/orders/25"]')).not.toBeNull();
    expect(row.querySelector('time')?.getAttribute('datetime')).toBe('2026-09-10T08:00:00Z');
  });

  it('keeps packaging read-only on an inactive Company', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    packagingApi.getBalance.and.returnValue(of([{ packagingTypeId: '1', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 1, balance: 0n }]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("solde et l'historique restent consultables");
    for (const button of Array.from(fixture.nativeElement.querySelectorAll('.packaging-actions button')) as HTMLButtonElement[]) expect(button.disabled).toBeTrue();
  });

  it('creates one manual return then reloads authoritative balance and history', () => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    const balance = [{ packagingTypeId: '1', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 1, balance: 0n }];
    packagingApi.getBalance.and.returnValues(of(balance), of([{ ...balance[0], balance: -5n }]));
    packagingApi.getMovements.and.returnValues(of([]), of([]));
    const pending = new Subject<{ movement: never; balance: bigint }>();
    packagingApi.createMovement.and.returnValue(pending);
    const page = TestBed.createComponent(AdminCompanyDetailPage).componentInstance; page.ngOnInit();
    page.openMovementDialog('RETURN', null);
    page.movementForm.patchValue({ quantity: '5', occurredAt: '2026-09-10T08:00:00Z', reason: ' Retour physique ' });
    page.createMovement(); page.createMovement();
    expect(packagingApi.createMovement).toHaveBeenCalledOnceWith('9007199254740993', { packaging_type_id: '1', movement_type: 'RETURN', quantity: 5, occurred_at: '2026-09-10T08:00:00Z', reason: 'Retour physique' });
    pending.next({ movement: undefined as never, balance: -5n }); pending.complete();
    expect(packagingApi.getBalance).toHaveBeenCalledTimes(2); expect(page.packagingMessage()).toBe('Mouvement enregistré.'); expect(page.movementDialog()).toBeNull();
  });

  it('maps controlled movement errors and retains the form for manual retry', () => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    packagingApi.getBalance.and.returnValue(of([{ packagingTypeId: '1', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 1, balance: 0n }]));
    packagingApi.createMovement.and.returnValue(throwError(() => ({ error: { error: { code: 'opening_balance_exists' } } })));
    const page = TestBed.createComponent(AdminCompanyDetailPage).componentInstance; page.ngOnInit(); page.openMovementDialog('OPENING_BALANCE', null);
    page.movementForm.patchValue({ quantity: '20', occurredAt: '2026-09-10T08:00:00Z', reason: 'Initial' }); page.createMovement();
    expect(page.movementError()).toContain('Utilisez un ajustement'); expect(page.movementDialog()).toBe('OPENING_BALANCE');
  });

  it('closes a movement dialog with Escape and restores focus', fakeAsync(() => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    packagingApi.getBalance.and.returnValue(of([{ packagingTypeId: '1', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 1, balance: 0n }]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); document.body.appendChild(fixture.nativeElement); fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('.packaging-actions button') as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    (fixture.nativeElement.querySelector('#packaging-movement-title')?.closest('[role="dialog"]') as HTMLElement).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges(); tick(); expect(fixture.componentInstance.movementDialog()).toBeNull(); expect(document.activeElement).toBe(trigger);
  }));

  it('describes the movement dialog and focuses the first invalid Packaging field', fakeAsync(() => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    packagingApi.getBalance.and.returnValue(of([{ packagingTypeId: '1', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 1, balance: 0n }]));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); document.body.appendChild(fixture.nativeElement); fixture.detectChanges();
    (fixture.nativeElement.querySelector('.packaging-actions button') as HTMLButtonElement).click(); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('.packaging-dialog') as HTMLElement;
    expect(dialog.getAttribute('aria-describedby')).toBe('packaging-movement-description');
    expect(dialog.querySelector('#packaging-movement-description')?.textContent).toContain('Company');
    expect(dialog.querySelector('#packaging-quantity-help')?.textContent).toContain('strictement positif');
    const page = fixture.componentInstance;
    page.movementForm.patchValue({ quantity: '0', occurredAt: '2026-09-10T08:00:00Z', reason: 'Retour' });
    page.createMovement(); fixture.detectChanges(); tick();
    expect(document.activeElement?.getAttribute('formcontrolname')).toBe('quantity');
    page.movementForm.patchValue({ quantity: '2', occurredAt: 'invalid', reason: 'Retour' });
    page.createMovement(); fixture.detectChanges(); tick();
    expect(document.activeElement?.getAttribute('formcontrolname')).toBe('occurredAt');
    page.movementForm.patchValue({ quantity: '2', occurredAt: '2026-09-10T08:00:00Z', reason: ' ' });
    page.createMovement(); fixture.detectChanges(); tick();
    expect(document.activeElement?.getAttribute('formcontrolname')).toBe('reason');
    expect(packagingApi.createMovement).not.toHaveBeenCalled();
    page.closeMovementDialog(); fixture.detectChanges(); tick();
  }));

  it('restores the Packaging trigger focus after a successful movement and reload', fakeAsync(() => {
    api.getCompany.and.returnValue(of({ ...companyFixture(), active: true }));
    const balance = [{ packagingTypeId: '1', name: 'G1', unitValueCents: 1000, active: true, sortOrder: 1, balance: 0n }];
    const refreshedBalance = new Subject<typeof balance>(), refreshedMovements = new Subject<readonly never[]>();
    packagingApi.getBalance.and.returnValues(of(balance), refreshedBalance);
    packagingApi.getMovements.and.returnValues(of([]), refreshedMovements);
    packagingApi.createMovement.and.returnValue(of({ movement: undefined as never, balance: -2n }));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); document.body.appendChild(fixture.nativeElement); fixture.detectChanges();
    const trigger = fixture.nativeElement.querySelector('.packaging-actions button') as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.movementForm.patchValue({ quantity: '2', occurredAt: '2026-09-10T08:00:00Z', reason: 'Retour' });
    page.createMovement(); fixture.detectChanges();
    expect(page.movementDialog()).toBeNull();
    expect(packagingApi.getBalance).toHaveBeenCalledTimes(2);
    expect(packagingApi.getMovements).toHaveBeenCalledTimes(1);
    expect(trigger.disabled).toBeTrue();
    refreshedBalance.next(balance); refreshedBalance.complete(); fixture.detectChanges();
    expect(packagingApi.getMovements).toHaveBeenCalledTimes(2);
    expect(trigger.disabled).toBeTrue();
    refreshedMovements.next([]); refreshedMovements.complete(); fixture.detectChanges(); tick();
    expect(page.packagingMessage()).toBe('Mouvement enregistré.');
    expect(document.activeElement).toBe(trigger);
  }));
});

function companyFixture(): AdminCompanyDetail {
  return { id: '9007199254740993', name: 'Company', email: null, phone: null, address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: false, createdAt: new Date('2026-09-09T10:00:00Z'), updatedAt: '2026-09-09T12:00:00.123456Z', mainAccount: { id: '9223372036854775807', customerNumber: 'CLIENT-1', email: 'login@example.invalid', firstName: 'Alice', lastName: 'Example', phone: null, active: true } };
}

function association(id: string, active: boolean, employeeActive: boolean) {
  return { employee: { id, firstName: 'Employee', lastName: id, email: `employee-${id}@example.invalid`, active: employeeActive }, active, createdAt: new Date('2026-09-09T10:00:00Z'), updatedAt: '2026-09-09T10:00:00.123456Z' };
}

function adminEmployee(id: string, active: boolean) {
  return { id, email: `employee-${id}@example.invalid`, firstName: 'Employee', lastName: id, role: 'EMPLOYEE' as const, customerType: 'INDIVIDUAL' as const, active, company: null, createdAt: new Date(), updatedAt: new Date() };
}
