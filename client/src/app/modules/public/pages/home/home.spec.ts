import { signal } from '@angular/core';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideTransloco, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';

import { LocaleService } from '../../../../core/i18n/locale.service';
import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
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
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: LocaleService, useValue: { activeLanguage: signal('fr') } },
      ],
    }).compileComponents();
    const service = TestBed.inject(TranslocoService);
    await firstValueFrom(service.load('fr'));
    service.setActiveLang('fr');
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

  it('keeps long translated Hero titles inside the text column without breaking words', async () => {
    const service = TestBed.inject(TranslocoService);
    await firstValueFrom(service.load('de'));
    service.setActiveLang('de');
    const fixture = TestBed.createComponent(HomePage);
    fixture.detectChanges();
    const root: HTMLElement = fixture.nativeElement;
    const page = root.querySelector<HTMLElement>('.home-page')!;
    const copy = root.querySelector<HTMLElement>('.hero-copy')!;
    const title = root.querySelector<HTMLElement>('#home-title')!;
    const styles = getComputedStyle(title);

    expect(getComputedStyle(copy).minWidth).toBe('0px');
    expect(styles.wordBreak).toBe('normal');
    expect(styles.overflowWrap).toBe('normal');
    expect(styles.hyphens).toBe('none');
    expect(title.getBoundingClientRect().right).toBeLessThanOrEqual(
      copy.getBoundingClientRect().right,
    );
    expect(page.scrollWidth).toBe(page.clientWidth);
    fixture.destroy();
  });

  it('updates once per second and cleans up its timer on destruction', fakeAsync(() => {
    const interval = spyOn(window, 'setInterval').and.callThrough();
    const clear = spyOn(window, 'clearInterval').and.callThrough();
    const fixture = TestBed.createComponent(HomePage);
    expect(fixture.componentInstance.countdown()).toBe('--:--:--');
    expect(interval).not.toHaveBeenCalled();
    fixture.detectChanges();
    expect(fixture.componentInstance.countdown()).toMatch(/^\d{2}:\d{2}:\d{2}$/);
    expect(interval).toHaveBeenCalledTimes(1);
    tick(1_000);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.countdown').textContent).toBe(
      fixture.componentInstance.countdown(),
    );
    fixture.destroy();
    expect(clear).toHaveBeenCalledTimes(1);
  }));

  it('renders essential Home content in every supported language without raw keys', async () => {
    const service = TestBed.inject(TranslocoService);
    const fixture = TestBed.createComponent(HomePage);
    const expected = {
      fr: ['Votre épicerie,', 'Pourquoi FoodShop', 'Nos univers'],
      de: ['Ihr Lebensmittelgeschäft', 'Warum FoodShop', 'Unsere Produktwelten', 'Haushalt & Reinigung'],
      it: ['Il vostro negozio di alimentari', 'Perché FoodShop', 'Le nostre categorie', 'VAI AL NEGOZIO'],
      en: ['Your grocery store', 'Why FoodShop', 'Our ranges', 'Meat', 'Your FoodShop account is ready for you.'],
    } as const;
    const hero = {
      fr: 'Votre épicerie, en ligne.',
      de: 'Ihr Lebensmittelgeschäft online.',
      it: 'Il vostro negozio di alimentari online.',
      en: 'Your grocery store online.',
    } as const;

    for (const [language, labels] of Object.entries(expected)) {
      await firstValueFrom(service.load(language));
      service.setActiveLang(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent;
      for (const label of labels) expect(text).withContext(language).toContain(label);
      expect(
        `${service.translate('home.hero.title')} ${service.translate('home.hero.emphasis')}`,
      ).withContext(language).toBe(hero[language as keyof typeof hero]);
      expect(text).withContext(language).not.toContain('home.');
    }
    fixture.destroy();
  });
});
