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
    expect(fixture.nativeElement.querySelector('a').getAttribute('href')).toBe('/login');
  });

  it('uses the established destination helper for authenticated identities', () => {
    const session = TestBed.inject(SessionState);
    const scenarios = [
      { role: 'ADMIN', customerType: 'INDIVIDUAL', destination: '/admin' },
      { role: 'USER', customerType: 'INDIVIDUAL', destination: '/shop' },
      { role: 'EMPLOYEE', customerType: 'INDIVIDUAL', destination: '/shop/orders' },
    ] as const;

    for (const scenario of scenarios) {
      session.setAuthenticated({ userId: '42', email: 'person@example.invalid', ...scenario });
      const fixture = TestBed.createComponent(NotFoundPage);
      fixture.detectChanges();
      expect(fixture.componentInstance.returnDestination()).toBe(scenario.destination);
    }
  });
});
