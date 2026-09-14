import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { AuthSessionCoordinator } from '../../../../core/auth/auth-session-coordinator';
import { CartSessionCoordinator } from '../../shell/cart-session-coordinator';
import { ProfileApiService } from '../data-access/profile-api.service';
import { IndividualProfile } from '../models/profile.models';
import { ProfilePage } from './profile';

describe('ProfilePage', () => {
  let api: jasmine.SpyObj<ProfileApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ProfileApiService>('ProfileApiService', ['getProfile']);
    await TestBed.configureTestingModule({
      imports: [ProfilePage],
      providers: [
        provideRouter([]),
        { provide: ProfileApiService, useValue: api },
        {
          provide: AuthSessionCoordinator,
          useValue: jasmine.createSpyObj<AuthSessionCoordinator>('AuthSessionCoordinator', ['logout']),
        },
        {
          provide: CartSessionCoordinator,
          useValue: jasmine.createSpyObj<CartSessionCoordinator>('CartSessionCoordinator', ['detachUser']),
        },
      ],
    }).compileComponents();
  });

  it('shows an accessible loading state then the read-only semantic profile', () => {
    const response = new Subject<IndividualProfile>();
    api.getProfile.and.returnValue(response);
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Chargement de votre profil');

    response.next(profile());
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('h1').textContent).toContain('Mon profil');
    expect(fixture.nativeElement.querySelectorAll('h2').length).toBe(3);
    expect(fixture.nativeElement.querySelectorAll('dl').length).toBe(3);
    expect(fixture.nativeElement.textContent).toContain('Ada@Example.invalid');
    expect(fixture.nativeElement.textContent).toContain('C-42');
    expect(fixture.nativeElement.querySelector('form')).toBeNull();
    expect(fixture.nativeElement.querySelector('input')).toBeNull();
    expect(fixture.nativeElement.textContent).not.toContain('Modifier');
    expect(fixture.nativeElement.textContent).not.toContain('Enregistrer');
  });

  it('presents nullable and incomplete legacy values without fake data', () => {
    api.getProfile.and.returnValue(
      of({ ...profile(), customerNumber: null, phone: null, postalCode: null, country: null }),
    );
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Informations client');
    expect(fixture.nativeElement.textContent.match(/Non renseigné/g)?.length).toBe(3);
    expect(fixture.nativeElement.textContent).not.toContain('undefined');
    expect(fixture.nativeElement.textContent).not.toContain('[object Object]');
  });

  it('shows a controlled error and retries', () => {
    api.getProfile.and.returnValues(throwError(() => new Error('PRIVATE')), of(profile()));
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert.textContent).toContain('Impossible de charger votre profil.');
    expect(alert.textContent).not.toContain('PRIVATE');
    (alert.querySelector('button') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(api.getProfile).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).toContain('Ada');
  });

  it('keeps the existing client navigation available', () => {
    api.getProfile.and.returnValue(of(profile()));
    const fixture = TestBed.createComponent(ProfilePage);
    fixture.detectChanges();
    const links = [...fixture.nativeElement.querySelectorAll('a')].map((link: HTMLAnchorElement) => link.getAttribute('href'));
    expect(links).toContain('/shop');
    expect(links).toContain('/shop/cart');
    expect(links).toContain('/shop/orders');
    expect(fixture.nativeElement.textContent).toContain('Se déconnecter');
  });

  it('keeps the profile structure within common mobile and desktop widths', () => {
    api.getProfile.and.returnValue(of(profile()));
    const originalWidth = window.innerWidth;
    const originalHeight = window.innerHeight;
    for (const width of [320, 375, 390, 768, 1024]) {
      window.resizeTo(width, 800);
      const fixture = TestBed.createComponent(ProfilePage);
      fixture.detectChanges();
      const shell = fixture.nativeElement.querySelector('.profile-shell') as HTMLElement;
      expect(shell.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
      fixture.destroy();
    }
    window.resizeTo(originalWidth, originalHeight);
  });
});

function profile(): IndividualProfile {
  return {
    customerNumber: 'C-42',
    firstName: 'Ada',
    lastName: 'Lovelace',
    email: 'Ada@Example.invalid',
    phone: '+41 00 000 00 00',
    address: 'Rue 1',
    postalCode: '1000',
    locality: 'Lausanne',
    country: 'CH',
  };
}
