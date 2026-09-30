import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, RouterOutlet } from '@angular/router';
import { provideTransloco, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';

import { FoodShopTranslocoLoader } from '../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../core/i18n/transloco.config';
import { LocaleService } from '../../core/i18n/locale.service';
import { LanguageSwitcher } from '../../shared/language-switcher/language-switcher';
import { PublicLayout } from './public-layout';

@Component({
  template: '<p>Contenu public de test</p>',
})
class PublicContentStub {}

describe('PublicLayout', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [PublicLayout],
      providers: [
        provideRouter([{ path: '', component: PublicContentStub }]),
        provideTransloco({
          config: foodshopTranslocoConfig(),
          loader: FoodShopTranslocoLoader,
        }),
      ],
    }).compileComponents();
    const service = TestBed.inject(TranslocoService);
    await firstValueFrom(service.load('fr'));
    service.setActiveLang('fr');
  });

  it('should create', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    expect(fixture.componentInstance).toBeTruthy();
  });

  it('should provide a child router outlet and the public footer', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    fixture.detectChanges();

    expect(fixture.debugElement.query(By.directive(RouterOutlet))).toBeTruthy();
    expect(fixture.nativeElement.querySelector('footer')).toBeTruthy();
    expect(fixture.debugElement.query(By.directive(LanguageSwitcher))).toBeTruthy();
  });

  it('integrates the language switcher in the shared public navigation before login', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    fixture.detectChanges();
    const header = fixture.nativeElement.querySelector('header.public-header');
    const nav = header.querySelector('nav.public-nav');
    const children = [...nav.children] as HTMLElement[];

    expect(header).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.public-utility-bar')).toBeNull();
    expect(nav.getAttribute('aria-label')).toBe('Navigation principale');
    expect(children.map((element) => element.textContent?.trim())).toEqual([
      'Accueil',
      'Contact',
      '🌐FR▾',
      'Se connecter ↗',
    ]);
    expect(children[2].tagName).toBe('APP-LANGUAGE-SWITCHER');
    expect((children[0] as HTMLAnchorElement).getAttribute('href')).toBe('/fr');
    expect((children[1] as HTMLAnchorElement).getAttribute('href')).toBe('/fr/contact');
    expect(fixture.nativeElement.querySelector('main app-language-switcher')).toBeNull();
    expect(fixture.nativeElement.querySelectorAll('main').length).toBe(1);
    expect(fixture.nativeElement.querySelectorAll('footer').length).toBe(1);
  });

  it('keeps Contact in the existing footer section as an accessible route link', () => {
    const fixture = TestBed.createComponent(PublicLayout);
    fixture.detectChanges();
    const links = [...fixture.nativeElement.querySelectorAll('footer a')] as HTMLAnchorElement[];
    const contact = links.find((link) => link.textContent?.trim() === 'Contact');

    expect(contact).toBeTruthy();
    expect(contact?.getAttribute('href')).toBe('/fr/contact');
    expect(fixture.nativeElement.querySelectorAll('.footer-content > section').length).toBe(3);
  });

  it('renders the public navigation and footer in every supported language', async () => {
    const service = TestBed.inject(TranslocoService);
    const fixture = TestBed.createComponent(PublicLayout);
    const expected = {
      fr: ['Accueil', 'Se connecter', 'Informations'],
      de: ['Startseite', 'Anmelden', 'Informationen'],
      it: ['Home', 'Accedi', 'Informazioni'],
      en: ['Home', 'Sign in', 'Information'],
    } as const;

    for (const [language, labels] of Object.entries(expected)) {
      await firstValueFrom(service.load(language));
      service.setActiveLang(language);
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent;
      for (const label of labels) expect(text).withContext(language).toContain(label);
    }
  });

  it('points Auth layout public links at the active localized Home and Contact pages', async () => {
    const locale = TestBed.inject(LocaleService);
    await locale.setLanguage('de');
    const fixture = TestBed.createComponent(PublicLayout);
    fixture.detectChanges();
    const navLinks = fixture.nativeElement.querySelectorAll('nav.public-nav > a') as NodeListOf<HTMLAnchorElement>;

    expect(navLinks[0].getAttribute('href')).toBe('/de');
    expect(navLinks[1].getAttribute('href')).toBe('/de/contact');
    await locale.setLanguage('fr');
  });
});
