import { signal } from '@angular/core';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { LocaleService } from '../../../../core/i18n/locale.service';
import { countdownToZurichMidnight, HomePage } from './home';

describe('countdownToZurichMidnight', () => {
  it('uses the Zurich civil clock rather than the browser timezone', () => {
    expect(countdownToZurichMidnight(new Date('2026-09-18T06:00:00Z'))).toBe('16:00:00');
    expect(countdownToZurichMidnight(new Date('2026-09-18T12:30:00Z'))).toBe('09:30:00');
  });

  it('rolls from the last second to 24:00:00 without a negative value', () => {
    expect(countdownToZurichMidnight(new Date('2026-09-18T21:59:59Z'))).toBe('00:00:01');
    expect(countdownToZurichMidnight(new Date('2026-09-18T22:00:00Z'))).toBe('24:00:00');
    expect(countdownToZurichMidnight(new Date('2026-09-18T22:00:01Z'))).toBe('23:59:59');
  });

  it('follows Zurich clock changes in spring and autumn', () => {
    expect(countdownToZurichMidnight(new Date('2026-03-29T00:30:00Z'))).toBe('22:30:00');
    expect(countdownToZurichMidnight(new Date('2026-03-29T01:30:00Z'))).toBe('20:30:00');
    expect(countdownToZurichMidnight(new Date('2026-10-25T00:30:00Z'))).toBe('21:30:00');
    expect(countdownToZurichMidnight(new Date('2026-10-25T01:30:00Z'))).toBe('21:30:00');
  });
});

describe('HomePage', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [HomePage],
      providers: [
        provideRouter([]),
        { provide: LocaleService, useValue: { activeLanguage: signal('fr') } },
      ],
    }).compileComponents();
  });

  it('renders the public Home content without duplicating the shared layout header', () => {
    const fixture = TestBed.createComponent(HomePage);
    fixture.detectChanges();
    const root: HTMLElement = fixture.nativeElement;

    expect(root.querySelector('header')).toBeNull();
    expect(root.querySelector('.delivery-strip')).not.toBeNull();
    expect(root.querySelector('.hero')).not.toBeNull();
    expect(root.querySelector('.why')).not.toBeNull();
    expect(root.querySelector('.how')).not.toBeNull();
    expect(root.querySelector('.universes')).not.toBeNull();
    expect(root.querySelector('.service')).not.toBeNull();
    expect(root.querySelector('.final-cta')).not.toBeNull();
    expect(root.querySelectorAll('h1')).toHaveSize(1);
    expect(root.querySelector('h1')?.textContent).toContain('Votre épicerie,');
    expect(root.querySelector('h1')?.textContent).toContain('en ligne.');
    expect(root.querySelectorAll('.universe')).toHaveSize(6);
    expect(root.querySelector('a[href="/login"]')).not.toBeNull();
    expect(root.querySelector('a[href="/fr/contact"]')).not.toBeNull();
    expect(root.querySelector('a[href="/shop"]')).not.toBeNull();
    fixture.destroy();
  });

  it('keeps decorative icons silent and does not announce every countdown second', () => {
    const fixture = TestBed.createComponent(HomePage);
    fixture.detectChanges();
    const root: HTMLElement = fixture.nativeElement;
    expect(root.querySelectorAll('.delivery-icon[aria-hidden="true"]')).toHaveSize(3);
    expect(root.querySelector('.hero-art[aria-hidden="true"] img[alt=""]')).not.toBeNull();
    expect(root.querySelectorAll('.universe img[alt=""][aria-hidden="true"]')).toHaveSize(6);
    expect(root.querySelector('.countdown[aria-live]')).toBeNull();
    fixture.destroy();
  });

  it('updates once per second and cleans up its timer on destruction', fakeAsync(() => {
    const clear = spyOn(window, 'clearInterval').and.callThrough();
    const fixture = TestBed.createComponent(HomePage);
    fixture.detectChanges();
    expect(fixture.componentInstance.countdown()).toMatch(/^\d{2}:\d{2}:\d{2}$/);
    tick(1_000);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.countdown').textContent).toBe(
      fixture.componentInstance.countdown(),
    );
    fixture.destroy();
    expect(clear).toHaveBeenCalledTimes(1);
  }));
});
