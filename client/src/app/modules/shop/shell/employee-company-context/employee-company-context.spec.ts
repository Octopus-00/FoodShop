import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideTransloco } from '@jsverse/transloco';

import { LOCALE_LOCAL_STORAGE, LOCALE_NAVIGATOR, LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { EmployeeCompany } from '../../data-access/employee-companies-api.models';
import { ShopContextService, ShopContextStatus } from '../shop-context';
import { EmployeeCompanyContext } from './employee-company-context';

describe('EmployeeCompanyContext', () => {
  let context: ContextStub;

  beforeEach(async () => {
    context = new ContextStub();
    await TestBed.configureTestingModule({
      imports: [EmployeeCompanyContext],
      providers: [
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LOCALE_LOCAL_STORAGE, useValue: null },
        { provide: LOCALE_NAVIGATOR, useValue: { languages: ['fr-CH'], language: 'fr-CH' } },
        { provide: ShopContextService, useValue: context },
      ],
    }).compileComponents();
    await TestBed.inject(LocaleService).setLanguage('fr');
  });

  it('initializes and exposes the controlled zero-Company state', () => {
    context.status.set('ready');
    const fixture = TestBed.createComponent(EmployeeCompanyContext);
    fixture.detectChanges();

    expect(context.initialize).toHaveBeenCalledOnceWith();
    expect(fixture.nativeElement.textContent).toContain(
      'Aucune entreprise disponible pour votre compte.',
    );
  });

  it('shows the sole automatically selected Company', () => {
    context.status.set('ready');
    context.companies.set([{ companyId: '10', name: 'Entreprise A' }]);
    context.selectedCompany.set({ companyId: '10', name: 'Entreprise A' });
    context.selectedCompanyId.set('10');
    const fixture = TestBed.createComponent(EmployeeCompanyContext);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Entreprise actuelle');
    expect(fixture.nativeElement.textContent).toContain('Entreprise A');
    expect(fixture.nativeElement.querySelector('select')).toBeNull();
  });

  it('requires an explicit accessible selection for several Companies', () => {
    context.status.set('ready');
    context.companies.set([
      { companyId: '10', name: 'Entreprise A' },
      { companyId: '9007199254740993', name: 'Entreprise B' },
    ]);
    const fixture = TestBed.createComponent(EmployeeCompanyContext);
    fixture.detectChanges();
    const select = fixture.nativeElement.querySelector('select') as HTMLSelectElement;

    expect(select.labels.item(0)?.textContent).toContain('Choisir l’entreprise');
    expect(fixture.nativeElement.textContent).toContain(
      'Sélectionnez une entreprise avant de préparer un panier.',
    );
    select.value = '9007199254740993';
    select.dispatchEvent(new Event('change'));

    expect(context.selectCompany).toHaveBeenCalledOnceWith('9007199254740993');
  });

  it('shows accessible loading and retry states', () => {
    context.status.set('loading');
    const fixture = TestBed.createComponent(EmployeeCompanyContext);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]')).toBeTruthy();

    context.status.set('error');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).toBeTruthy();
    (fixture.nativeElement.querySelector('button') as HTMLButtonElement).click();
    expect(context.refresh).toHaveBeenCalledOnceWith();
  });

  it('translates the Company context without changing the selected Company', async () => {
    context.status.set('ready');
    context.companies.set([{ companyId: '10', name: 'Entreprise A' }]);
    context.selectedCompany.set({ companyId: '10', name: 'Entreprise A' });
    context.selectedCompanyId.set('10');
    const fixture = TestBed.createComponent(EmployeeCompanyContext);
    fixture.detectChanges();

    await TestBed.inject(LocaleService).setLanguage('en');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Current company');
    expect(fixture.nativeElement.textContent).toContain('Entreprise A');
    expect(context.selectedCompanyId()).toBe('10');
  });
});

class ContextStub {
  readonly status = signal<ShopContextStatus>('idle');
  readonly companies = signal<readonly EmployeeCompany[]>([]);
  readonly selectedCompanyId = signal<string | null>(null);
  readonly selectedCompany = signal<EmployeeCompany | null>(null);
  readonly initialize = jasmine.createSpy('initialize');
  readonly refresh = jasmine.createSpy('refresh');
  readonly selectCompany = jasmine.createSpy('selectCompany').and.returnValue(true);
}
