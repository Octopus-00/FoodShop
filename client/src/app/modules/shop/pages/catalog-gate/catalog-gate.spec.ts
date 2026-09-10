import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { SessionState } from '../../../../core/session/session-state';
import { EmployeeCompanyContext } from '../../components/employee-company-context/employee-company-context';
import { CatalogState } from '../../state/catalog-state';
import { ShopContextService } from '../../state/shop-context';
import { ShopStatusService, ShopStatusState } from '../../state/shop-status';
import { CatalogPage } from '../catalog/catalog';
import { CatalogGatePage } from './catalog-gate';

@Component({ selector: 'app-catalog', template: '<p data-testid="catalog">Catalogue</p>' })
class CatalogStub {}

@Component({ selector: 'app-employee-company-context', template: '<p>Company selector</p>' })
class EmployeeCompanyContextStub {}

describe('CatalogGatePage', () => {
  const status = signal<ShopStatusState>('closed');
  const selectedCompanyId = signal<string | null>(null);
  const context = { selectedCompanyId, initialize: jasmine.createSpy('initialize') };
  const shopStatus = { state: status, refresh: jasmine.createSpy('refresh') };
  const catalog = { setCompanyContext: jasmine.createSpy('setCompanyContext') };

  beforeEach(async () => {
    status.set('closed');
    selectedCompanyId.set(null);
    context.initialize.calls.reset();
    shopStatus.refresh.calls.reset();
    catalog.setCompanyContext.calls.reset();
    await TestBed.configureTestingModule({
      imports: [CatalogGatePage],
      providers: [
        provideRouter([]),
        { provide: ShopContextService, useValue: context },
        { provide: ShopStatusService, useValue: shopStatus },
        { provide: CatalogState, useValue: catalog },
      ],
    })
      .overrideComponent(CatalogGatePage, {
        remove: { imports: [CatalogPage, EmployeeCompanyContext] },
        add: { imports: [CatalogStub, EmployeeCompanyContextStub] },
      })
      .compileComponents();
  });

  it('does not instantiate or render catalogue data while Company Shop is closed', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Le Shop Company est actuellement fermé.');
    expect(fixture.nativeElement.textContent).toContain("Vous pourrez consulter le catalogue pendant les horaires d'ouverture.");
    expect(fixture.nativeElement.querySelector('a[href="/shop/cart"]')).toBeTruthy();
  });

  it('renders the catalogue only after authoritative open status', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '1', email: 'c@example.invalid', role: 'USER', customerType: 'COMPANY' });
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    status.set('open');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
  });

  it('initializes Employee context and forwards Company switches to catalogue state', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '2', email: 'e@example.invalid', role: 'EMPLOYEE', customerType: 'INDIVIDUAL' });
    status.set('context-required');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(context.initialize).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeNull();
    selectedCompanyId.set('9007199254740993');
    fixture.detectChanges();
    expect(catalog.setCompanyContext).toHaveBeenCalledWith('9007199254740993');
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
    selectedCompanyId.set('9223372036854775807');
    fixture.detectChanges();
    expect(catalog.setCompanyContext).toHaveBeenCalledWith('9223372036854775807');
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
  });

  it('lets Individual enter without Company status', () => {
    TestBed.inject(SessionState).setAuthenticated({ userId: '3', email: 'i@example.invalid', role: 'USER', customerType: 'INDIVIDUAL' });
    status.set('idle');
    const fixture = TestBed.createComponent(CatalogGatePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="catalog"]')).toBeTruthy();
  });
});
