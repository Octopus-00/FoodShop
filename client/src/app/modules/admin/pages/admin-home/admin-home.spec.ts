import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';

import { AdminHomePage } from './admin-home';

describe('AdminHomePage', () => {
  let authSession: jasmine.SpyObj<AuthSessionCoordinator>;
  let router: Router;

  beforeEach(async () => {
    authSession = jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']);
    await TestBed.configureTestingModule({
      imports: [AdminHomePage],
      providers: [provideRouter([]), { provide: AuthSessionCoordinator, useValue: authSession }],
    }).compileComponents();
    router = TestBed.inject(Router);
  });

  it('should create and present an administration shell without a dashboard', () => {
    const fixture = TestBed.createComponent(AdminHomePage);
    fixture.detectChanges();
    const element: HTMLElement = fixture.nativeElement;

    expect(fixture.componentInstance).toBeTruthy();
    expect(element.querySelector('h1')?.textContent).toContain('Administration');
    expect(element.textContent).toContain("Espace d'administration FoodShop.");
    expect(element.querySelector('table, canvas')).toBeNull();
  });

  it('should logout once and navigate to login after success', async () => {
    authSession.logout.and.returnValue(of(undefined));
    const navigate = spyOn(router, 'navigateByUrl').and.resolveTo(true);
    const fixture = TestBed.createComponent(AdminHomePage);
    fixture.detectChanges();

    clickLogout(fixture.nativeElement);
    await fixture.whenStable();

    expect(authSession.logout).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledOnceWith('/login');
  });

  it('should prevent repeated logout while the request is pending', () => {
    const pending = new Subject<void>();
    authSession.logout.and.returnValue(pending);
    const fixture = TestBed.createComponent(AdminHomePage);
    fixture.detectChanges();

    fixture.componentInstance.logout();
    fixture.componentInstance.logout();
    fixture.detectChanges();

    expect(authSession.logout).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('button').disabled).toBeTrue();
    expect(fixture.nativeElement.querySelector('button').textContent).toContain('DÉCONNEXION…');
  });

  it('should restore the button and show a public error without navigating', () => {
    authSession.logout.and.returnValue(throwError(() => new Error('SENSITIVE_DETAIL')));
    const navigate = spyOn(router, 'navigateByUrl');
    const fixture = TestBed.createComponent(AdminHomePage);
    fixture.detectChanges();

    clickLogout(fixture.nativeElement);
    fixture.detectChanges();

    const element: HTMLElement = fixture.nativeElement;
    expect(navigate).not.toHaveBeenCalled();
    expect(element.querySelector('button')?.hasAttribute('disabled')).toBeFalse();
    expect(element.querySelector('[role="alert"]')?.textContent).toContain(
      'Impossible de vous déconnecter. Réessayez.',
    );
    expect(element.textContent).not.toContain('SENSITIVE_DETAIL');
  });
});

function clickLogout(element: HTMLElement): void {
  (element.querySelector('button') as HTMLButtonElement).click();
}
