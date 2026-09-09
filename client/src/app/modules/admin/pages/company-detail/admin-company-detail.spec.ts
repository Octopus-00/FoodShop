import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompanyDetail } from '../../data-access/admin-companies-api.models';
import { AdminCompanyDetailPage } from './admin-company-detail';

describe('AdminCompanyDetailPage', () => {
  let api: jasmine.SpyObj<AdminCompaniesApiService>;
  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminCompaniesApiService', ['getCompany', 'updateCompany']);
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
});

function companyFixture(): AdminCompanyDetail {
  return { id: '9007199254740993', name: 'Company', email: null, phone: null, address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: false, createdAt: new Date('2026-09-09T10:00:00Z'), updatedAt: '2026-09-09T12:00:00.123456Z', mainAccount: { id: '9223372036854775807', customerNumber: 'CLIENT-1', email: 'login@example.invalid', firstName: 'Alice', lastName: 'Example', phone: null, active: true } };
}
