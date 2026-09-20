import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { SessionState } from '../../session/session-state';
import { NotFoundPage } from './not-found';

describe('NotFoundPage', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [NotFoundPage],
      providers: [provideRouter([])],
    }).compileComponents();
  });

  it('shows generic accessible content and focuses the heading', () => {
    TestBed.inject(SessionState).setAnonymous();
    const fixture = TestBed.createComponent(NotFoundPage);
    fixture.detectChanges();

    const heading = fixture.nativeElement.querySelector('h1') as HTMLHeadingElement;
    expect(fixture.nativeElement.textContent).toContain('404');
    expect(heading.textContent).toContain('Page introuvable');
    expect(fixture.nativeElement.textContent).toContain('La page que vous recherchez n’existe pas ou n’est plus disponible.');
    expect(document.activeElement).toBe(heading);
    expect(fixture.nativeElement.querySelector('a').getAttribute('href')).toBe('/');
  });

  it('links to the public home while the session is unknown or anonymous', () => {
    const session = TestBed.inject(SessionState);
    const fixture = TestBed.createComponent(NotFoundPage);
    fixture.detectChanges();
    const link = fixture.nativeElement.querySelector('a') as HTMLAnchorElement;
    expect(link.getAttribute('href')).toBe('/');

    session.setAnonymous();
    fixture.detectChanges();
    expect(link.getAttribute('href')).toBe('/');
  });

  for (const identity of [
    { role: 'USER', customerType: 'INDIVIDUAL', destination: '/shop' },
    { role: 'USER', customerType: 'COMPANY', destination: '/shop' },
    { role: 'EMPLOYEE', customerType: 'INDIVIDUAL', destination: '/shop' },
    { role: 'EMPLOYEE', customerType: 'COMPANY', destination: '/shop' },
    { role: 'ADMIN', customerType: 'INDIVIDUAL', destination: '/admin' },
  ] as const) {
    it(`links ${identity.role} ${identity.customerType} directly to ${identity.destination}`, () => {
      const session = TestBed.inject(SessionState);
      session.setAuthenticated({
        userId: '42',
        email: 'user@example.invalid',
        role: identity.role,
        customerType: identity.customerType,
      });
      const fixture = TestBed.createComponent(NotFoundPage);
      fixture.detectChanges();

      expect(fixture.nativeElement.querySelector('a').getAttribute('href'))
        .toBe(identity.destination);
    });
  }
});
