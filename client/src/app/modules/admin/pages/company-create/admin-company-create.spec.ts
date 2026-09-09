import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { Subject, throwError } from 'rxjs';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCreatedCompany } from '../../data-access/admin-companies-api.models';
import { AdminCompanyCreatePage } from './admin-company-create';

describe('AdminCompanyCreatePage', () => {
  let api: jasmine.SpyObj<AdminCompaniesApiService>;
  let router: Router;
  beforeEach(async () => {
    api = jasmine.createSpyObj('AdminCompaniesApiService', ['createCompany']);
    await TestBed.configureTestingModule({ imports: [AdminCompanyCreatePage], providers: [provideRouter([]), { provide: AdminCompaniesApiService, useValue: api }] }).compileComponents();
    router = TestBed.inject(Router);
  });

  it('shows separate account, company and authoritative address fields without server fields', () => {
    const fixture = TestBed.createComponent(AdminCompanyCreatePage); fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const label of ['Compte principal', 'Société', 'Adresse de la société', 'Numéro client', 'Email de connexion', 'Email commercial']) expect(text).toContain(label);
    for (const field of ['role', 'customerType', 'active', 'companyNumber', 'mainAccountUserId']) expect(fixture.nativeElement.querySelector(`[formcontrolname="${field}"]`)).toBeNull();
  });

  it('validates exact password, required address and email whitespace', () => {
    const page = TestBed.createComponent(AdminCompanyCreatePage).componentInstance; fillValid(page);
    expect(page.form.valid).toBeTrue();
    page.form.controls.password.setValue('123456789'); expect(page.form.controls.password.invalid).toBeTrue();
    page.form.controls.password.setValue('éééééééééé'); expect(page.form.controls.password.valid).toBeTrue();
    page.form.controls.address.setValue(' '); expect(page.form.controls.address.invalid).toBeTrue();
    page.form.controls.address.setValue('Rue'); page.form.controls.companyEmail.setValue(' sales@example.invalid '); expect(page.form.controls.companyEmail.invalid).toBeTrue();
  });

  it('submits once, omits forbidden fields and clears password on success', () => {
    const pending = new Subject<AdminCreatedCompany>(); api.createCompany.and.returnValue(pending);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const page = TestBed.createComponent(AdminCompanyCreatePage).componentInstance; fillValid(page);
    page.submit(); page.submit(); expect(api.createCompany).toHaveBeenCalledTimes(1);
    const body = api.createCompany.calls.mostRecent().args[0];
    expect(Object.keys(body.main_account)).not.toContain('address'); expect(Object.keys(body.main_account)).not.toContain('role');
    expect(Object.keys(body.company)).not.toContain('active'); expect(Object.keys(body.company)).not.toContain('company_number');
    pending.next(createdCompany());
    expect(page.form.controls.password.value).toBe('');
    expect(navigate).toHaveBeenCalledWith('/admin/companies', { state: { companyCreated: true, createdName: 'Company' } });
  });

  it('reports controlled conflicts and clears only the password', () => {
    for (const test of [{ code: 'email_already_exists', message: 'Cet email de connexion est déjà utilisé.' }, { code: 'customer_number_already_exists', message: 'Ce numéro client est déjà utilisé.' }, { code: 'internal_error', message: 'Impossible de créer la société.' }]) {
      api.createCompany.and.returnValue(throwError(() => ({ error: { error: { code: test.code } } })));
      const page = TestBed.createComponent(AdminCompanyCreatePage).componentInstance; fillValid(page); page.submit();
      expect(page.error()).toBe(test.message); expect(page.form.controls.password.value).toBe(''); expect(page.form.controls.name.value).toBe('Company');
    }
  });

  it('focuses the first invalid field', fakeAsync(() => {
    const fixture = TestBed.createComponent(AdminCompanyCreatePage); fixture.detectChanges(); fixture.componentInstance.submit(); fixture.detectChanges(); tick();
    expect(document.activeElement?.id).toBe('first-name');
  }));
});

function fillValid(page: AdminCompanyCreatePage): void { page.form.patchValue({ firstName: 'Alice', lastName: 'Example', loginEmail: 'login@example.invalid', password: '1234567890', name: 'Company', address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse' }); }
function createdCompany(): AdminCreatedCompany { return { id: '9223372036854775807', name: 'Company', email: null, phone: null, address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: true, createdAt: new Date(), updatedAt: new Date(), mainAccount: { id: '9007199254740993', customerNumber: null, email: 'login@example.invalid', firstName: 'Alice', lastName: 'Example', phone: null, active: true } }; }
