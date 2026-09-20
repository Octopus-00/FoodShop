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

  it('explains account, commercial contact and attempted invitation without adding credentials', () => {
    const fixture = TestBed.createComponent(AdminCompanyCreatePage); fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    expect(root.querySelectorAll('fieldset legend').length).toBe(3);
    expect(root.querySelector('.eyebrow')?.textContent).toContain('SOCIÉTÉS');
    expect(root.querySelector('a.back-link')?.getAttribute('href')).toBe('/admin/companies');
    expect(root.querySelector('label[for="login-email"]')?.textContent).toContain('Email de connexion');
    expect(root.querySelector('label[for="company-email"]')?.textContent).toContain('Email commercial');
    expect(root.querySelector('label[for="account-phone"]')?.textContent).toContain('Téléphone du compte');
    expect(root.querySelector('label[for="company-phone"]')?.textContent).toContain('Téléphone commercial');
    expect(root.querySelector('.section-help')?.textContent).toContain('permettra à la société de se connecter');
    expect(root.querySelector('.invitation-help')?.textContent).toContain("tentera d'envoyer");
    expect(root.textContent).not.toContain('recevra');
    expect(root.querySelector('input[type="password"]')).toBeNull();
    expect((root.querySelector('button[type="submit"]') as HTMLButtonElement).disabled).toBeTrue();
  });

  it('shows inline address errors with aria descriptions from existing control state', () => {
    const fixture = TestBed.createComponent(AdminCompanyCreatePage); fixture.detectChanges();
    const page = fixture.componentInstance;
    page.form.controls.address.markAsTouched();
    page.form.controls.postalCode.markAsTouched();
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    for (const id of ['address', 'postal-code']) {
      const input = root.querySelector(`#${id}`)!;
      expect(input.getAttribute('aria-invalid')).toBe('true');
      expect(input.getAttribute('aria-describedby')).toBe(`${id}-error`);
      expect(root.querySelector(`#${id}-error`)).not.toBeNull();
    }
    expect(api.createCompany).not.toHaveBeenCalled();
  });

  it('validates required address and email whitespace without an Admin password field', () => {
    const page = TestBed.createComponent(AdminCompanyCreatePage).componentInstance; fillValid(page);
    expect(page.form.valid).toBeTrue();
    expect('password' in page.form.controls).toBeFalse();
    page.form.controls.address.setValue(' '); expect(page.form.controls.address.invalid).toBeTrue();
    page.form.controls.address.setValue('Rue'); page.form.controls.companyEmail.setValue(' sales@example.invalid '); expect(page.form.controls.companyEmail.invalid).toBeTrue();
  });

  it('submits once and omits forbidden fields', () => {
    const pending = new Subject<AdminCreatedCompany>(); api.createCompany.and.returnValue(pending);
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const page = TestBed.createComponent(AdminCompanyCreatePage).componentInstance; fillValid(page);
    page.submit(); page.submit(); expect(api.createCompany).toHaveBeenCalledTimes(1);
    const body = api.createCompany.calls.mostRecent().args[0];
    expect(Object.keys(body.main_account)).not.toContain('address'); expect(Object.keys(body.main_account)).not.toContain('role');
    expect(Object.keys(body.company)).not.toContain('active'); expect(Object.keys(body.company)).not.toContain('company_number');
    pending.next(createdCompany());
    expect(Object.keys(body.main_account)).not.toContain('password');
    expect(navigate).toHaveBeenCalledWith('/admin/companies', { state: { companyCreated: true, passwordSetupStatus: 'INVITATION_SENT' } });
  });

  it('reports controlled conflicts and preserves the form', () => {
    for (const test of [{ code: 'email_already_exists', message: 'Cet email de connexion est déjà utilisé.' }, { code: 'customer_number_already_exists', message: 'Ce numéro client est déjà utilisé.' }, { code: 'internal_error', message: 'Impossible de créer la société.' }]) {
      api.createCompany.and.returnValue(throwError(() => ({ error: { error: { code: test.code } } })));
      const page = TestBed.createComponent(AdminCompanyCreatePage).componentInstance; fillValid(page); page.submit();
      expect(page.error()).toBe(test.message); expect(page.form.controls.name.value).toBe('Company');
    }
  });

  it('focuses the first invalid field', fakeAsync(() => {
    const fixture = TestBed.createComponent(AdminCompanyCreatePage); fixture.detectChanges(); fixture.componentInstance.submit(); fixture.detectChanges(); tick();
    expect(document.activeElement?.id).toBe('first-name');
  }));
});

function fillValid(page: AdminCompanyCreatePage): void { page.form.patchValue({ firstName: 'Alice', lastName: 'Example', loginEmail: 'login@example.invalid', name: 'Company', address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse' }); }
function createdCompany(): AdminCreatedCompany { return { id: '9223372036854775807', name: 'Company', email: null, phone: null, address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse', active: true, createdAt: new Date(), updatedAt: new Date(), mainAccount: { id: '9007199254740993', customerNumber: null, email: 'login@example.invalid', firstName: 'Alice', lastName: 'Example', phone: null, active: true }, passwordSetupStatus: 'INVITATION_SENT' }; }
