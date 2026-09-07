import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { HomePage } from './home';

describe('HomePage', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [HomePage],
      providers: [provideRouter([])],
    }).compileComponents();
  });

  it('should create', () => {
    const fixture = TestBed.createComponent(HomePage);
    expect(fixture.componentInstance).toBeTruthy();
  });

  it('should present the FoodShop identity and slogan', () => {
    const fixture = TestBed.createComponent(HomePage);
    fixture.detectChanges();
    const content = fixture.nativeElement.textContent;

    expect(content).toContain('FoodShop');
    expect(content).toContain('Des produits frais, simplement.');
  });

  it('should keep products unavailable and link login to its route', () => {
    const fixture = TestBed.createComponent(HomePage);
    fixture.detectChanges();
    const productButton: HTMLButtonElement = fixture.nativeElement.querySelector('button');
    const loginLink: HTMLAnchorElement = fixture.nativeElement.querySelector('a');

    expect(productButton.disabled).toBeTrue();
    expect(productButton.textContent).toContain('DÉCOUVRIR NOS PRODUITS');
    expect(loginLink.textContent).toContain('SE CONNECTER');
    expect(loginLink.getAttribute('href')).toBe('/login');
  });
});
