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
    expect(fixture.nativeElement.querySelector('.result-count')?.textContent).toContain('3 utilisateurs');
    const rows = [...fixture.nativeElement.querySelectorAll('tbody tr')] as HTMLElement[];
    expect(rows.length).toBe(3);
    expect(rows[0].querySelector('.role-badge')?.getAttribute('data-role')).toBe('ADMIN');
    expect(rows[1].querySelector('.role-badge')?.getAttribute('data-role')).toBe('EMPLOYEE');
    expect(rows[1].querySelector('.status-badge')?.textContent).toContain('Inactif');
    expect(rows[1].querySelectorAll('td')[3].textContent?.trim()).toBe('—');
    expect(rows[2].querySelectorAll('td')[3].textContent).toContain('Entreprise');
    expect(rows[0].querySelector('.identity-cell')?.textContent).toContain('test@example.invalid');
    const cards = [...fixture.nativeElement.querySelectorAll('.mobile article')] as HTMLElement[];
    expect(cards.length).toBe(3);
    for (const card of cards) {
      expect(card.querySelector('h2 a')?.getAttribute('aria-label')).toContain('Voir ou modifier');
      expect(card.querySelector('.card-identity')?.textContent).toContain('test@example.invalid');
      expect([...card.querySelectorAll('dt')].map((label) => label.textContent?.trim())).toEqual(['Type', 'Société', 'Créé le']);
      expect(card.querySelector('dl div:last-child dd')?.textContent).toContain('20.09.2026');
    }
    expect(cards[1].querySelector('.role-badge')?.textContent).toContain('Employé');
    expect(cards[1].querySelector('dl div:nth-child(2) dd')?.textContent?.trim()).toBe('—');
    expect(cards[2].querySelector('dl div:nth-child(2) dd')?.textContent).toContain('Entreprise');
  });

  it('shows the filtered total with a singular label', () => {
    api.list.and.returnValue(of({ items: [user('USER', 'INDIVIDUAL', true, null)], page: 1, limit: 40, total: 1n }));
    const fixture = TestBed.createComponent(AdminUsersPage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.result-count')?.textContent?.trim()).toBe('1 utilisateur');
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
  return { id: String(role), email: 'test@example.invalid', firstName: 'Test', lastName: 'Compte', role, customerType, active, company, createdAt: new Date('2026-09-20T10:15:00Z'), updatedAt: new Date('2026-09-20T10:15:00Z') };
}
