import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, throwError } from 'rxjs';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminUser } from '../../data-access/admin-users-api.models';
import { AdminUsersPage } from './admin-users';

describe('AdminUsersPage', () => {
  let api: jasmine.SpyObj<AdminUsersApiService>;
  beforeEach(() => {
    api = jasmine.createSpyObj('AdminUsersApiService', ['list']);
    TestBed.configureTestingModule({ imports: [AdminUsersPage], providers: [provideRouter([]), { provide: AdminUsersApiService, useValue: api }] });
  });

  it('renders all valid profiles read-only and provides the create route', () => {
    api.list.and.returnValue(of({ items: [user('ADMIN', 'INDIVIDUAL', true, null), user('EMPLOYEE', 'INDIVIDUAL', false, null), user('USER', 'COMPANY', true, { id: '9', name: 'Entreprise' })], page: 1, limit: 40, total: 3n }));
    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent;
    for (const value of ['Utilisateurs', 'Créer un utilisateur', 'Admin', 'Employé', 'Client', 'Particulier', 'Entreprise', 'Actif', 'Inactif']) expect(text).toContain(value);
    for (const forbidden of ['Modifier', 'Désactiver', 'Supprimer', 'mot de passe']) expect(text).not.toContain(forbidden);
    expect(fixture.nativeElement.querySelector('a[href="/admin/users/new"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/admin/users/ADMIN"]')?.getAttribute('aria-label')).toContain('Voir ou modifier');
  });

  it('shows controlled error and retries', () => {
    api.list.and.returnValues(throwError(() => new Error('private')), of({ items: [], page: 1, limit: 40, total: 0n }));
    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Impossible de charger les utilisateurs.');
    fixture.componentInstance.load();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Aucun utilisateur.');
    expect(api.list).toHaveBeenCalledTimes(2);
  });
});

function user(role: AdminUser['role'], customerType: AdminUser['customerType'], active: boolean, company: AdminUser['company']): AdminUser {
  return { id: String(role), email: 'test@example.invalid', firstName: 'Test', lastName: 'Compte', role, customerType, active, company, createdAt: new Date(), updatedAt: new Date() };
}
