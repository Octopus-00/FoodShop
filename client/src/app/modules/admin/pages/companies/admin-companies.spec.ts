import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, throwError } from 'rxjs';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompaniesPage } from './admin-companies';

describe('AdminCompaniesPage', () => {
  let api: jasmine.SpyObj<AdminCompaniesApiService>;
  const company = {
    id: '9007199254740993', name: 'Société Test',
    mainAccount: { id: '2', email: 'company@example.invalid', firstName: 'C', lastName: 'D', active: false },
    employeeCount: 3n, address: 'Rue', postalCode: '1000', locality: 'Lausanne', country: 'Suisse',
    phone: null, email: null, active: true,
    createdAt: new Date('2026-09-18T12:00:00Z'), updatedAt: new Date('2026-09-18T12:00:00Z'),
  };

  beforeEach(() => {
    api = jasmine.createSpyObj('AdminCompaniesApiService', ['list']);
    TestBed.configureTestingModule({
      imports: [AdminCompaniesPage],
      providers: [provideRouter([]), { provide: AdminCompaniesApiService, useValue: api }],
    });
  });

  it('renders total, company, account, distinct statuses, linked employees, date and detail action', () => {
    api.list.and.returnValue(of({ items: [company], page: 1, limit: 40, total: 1n }));
    const fixture = TestBed.createComponent(AdminCompaniesPage);
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    const table = root.querySelector('table')!;
    const card = root.querySelector('.company-card')!;
    expect(root.querySelector('.result-count')?.textContent).toContain('1 société');
    for (const scope of [table, card]) {
      const text = scope.textContent ?? '';
      for (const value of ['Société Test', 'C D', 'company@example.invalid', 'Société active', 'Compte inactif', '3 employés liés', 'Lausanne', '18.09.2026', 'Voir / Modifier']) {
        expect(text).toContain(value);
      }
      expect(text).not.toContain('employés actifs');
      expect(scope.querySelector('a[href="/admin/companies/9007199254740993"]')).not.toBeNull();
    }
    expect(card.textContent).toContain('Créée le');
    expect(card.textContent).toContain('Rue');
    for (const value of ['Désactiver', 'Supprimer', 'Ajouter employé']) expect(root.textContent).not.toContain(value);
  });

  it('uses singular linked-employee copy and plural filtered total', () => {
    api.list.and.returnValue(of({ items: [{ ...company, employeeCount: 1n }], page: 1, limit: 40, total: 2n }));
    const fixture = TestBed.createComponent(AdminCompaniesPage);
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    expect(root.querySelector('.result-count')?.textContent).toContain('2 sociétés');
    expect(root.querySelector('.company-card')?.textContent).toContain('1 employé lié');
  });

  it('shows the filtered empty state and its zero result count', () => {
    api.list.and.returnValue(of({ items: [], page: 1, limit: 40, total: 0n }));
    const fixture = TestBed.createComponent(AdminCompaniesPage);
    fixture.detectChanges();
    fixture.componentInstance.active.setValue('false');
    fixture.detectChanges();
    const root = fixture.nativeElement as HTMLElement;
    expect(root.textContent).toContain('0 sociétés');
    expect(root.textContent).toContain('Aucune société correspondante.');
    expect(api.list).toHaveBeenCalledWith(jasmine.objectContaining({ active: 'false' }));
  });

  it('shows error and retries to empty', () => {
    api.list.and.returnValues(
      throwError(() => new Error('private')),
      of({ items: [], page: 1, limit: 40, total: 0n }),
    );
    const fixture = TestBed.createComponent(AdminCompaniesPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger les sociétés.');
    fixture.componentInstance.load();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucune société.');
  });
});
