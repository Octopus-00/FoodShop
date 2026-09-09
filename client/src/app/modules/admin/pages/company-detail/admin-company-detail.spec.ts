import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompanyDetail } from '../../data-access/admin-companies-api.models';
import { AdminCompanyDetailPage } from './admin-company-detail';

describe('AdminCompanyDetailPage', () => {
  let api: jasmine.SpyObj<AdminCompaniesApiService>;
  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminCompaniesApiService', ['getCompany', 'updateCompany', 'activateCompany', 'deactivateCompany']);
    await TestBed.configureTestingModule({ imports: [AdminCompanyDetailPage], providers: [provideRouter([]), { provide: AdminCompaniesApiService, useValue: api }, { provide: ActivatedRoute, useValue: { snapshot: { paramMap: convertToParamMap({ id: '9007199254740993' }) } } }] }).compileComponents();
  });

  it('shows distinct Company and read-only main-account states with a User link', () => {
    api.getCompany.and.returnValue(of(companyFixture()));
    const fixture = TestBed.createComponent(AdminCompanyDetailPage); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const value of ['Entreprise', 'Inactive', 'Compte principal', 'Actif', 'login@example.invalid', 'CLIENT-1', 'Voir le compte principal']) expect(text).toContain(value);
    expect(fixture.nativeElement.querySelector('a[href="/admin/users/9223372036854775807"]')).not.toBeNull();
    for (const field of ['mainAccountUserId', 'customerNumber', 'loginEmail', 'active', 'companyNumber']) expect(fixture.nativeElement.querySelector(`[formcontrolname="${field}"]`)).toBeNull();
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
    const trigger = fixture.nativeElement.querySelector('#company-state-title ~ button') as HTMLButtonElement;
    trigger.focus(); trigger.click(); fixture.detectChanges();
    const dialog = fixture.nativeElement.querySelector('[role="alertdialog"]') as HTMLElement;
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges(); tick();
    expect(fixture.nativeElement.querySelector('[role="alertdialog"]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
    expect(api.deactivateCompany).not.toHaveBeenCalled();
  }));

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
});

function companyFixture(): AdminCompanyDetail {
  return { id: '9007199254740993', name: 'Company', email: null, phone: null, address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: false, createdAt: new Date('2026-09-09T10:00:00Z'), updatedAt: '2026-09-09T12:00:00.123456Z', mainAccount: { id: '9223372036854775807', customerNumber: 'CLIENT-1', email: 'login@example.invalid', firstName: 'Alice', lastName: 'Example', phone: null, active: true } };
}
