import { HttpErrorResponse } from '@angular/common/http';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideTransloco, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom, of, Subject, throwError } from 'rxjs';

import { FoodShopTranslocoLoader } from '../../../../core/i18n/transloco-loader';
import { foodshopTranslocoConfig } from '../../../../core/i18n/transloco.config';
import { ContactCaptcha } from '../../data-access/contact-api.models';
import { ContactApiService } from '../../data-access/contact-api.service';
import { ContactPage } from './contact';

const CAPTCHA: ContactCaptcha = {
  id: 'A'.repeat(43),
  imageSrc: 'data:image/png;base64,iVBORw==',
  expiresInSeconds: 300,
};
const CAPTCHA_B: ContactCaptcha = {
  id: 'B'.repeat(43),
  imageSrc: 'data:image/png;base64,iVBORw0KGgo=',
  expiresInSeconds: 300,
};

describe('ContactPage', () => {
  let api: jasmine.SpyObj<ContactApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ContactApiService>('ContactApiService', ['loadCaptcha', 'sendContact']);
    api.loadCaptcha.and.returnValue(of(CAPTCHA));
    await TestBed.configureTestingModule({
      imports: [ContactPage],
      providers: [
        provideRouter([]),
        provideTransloco({ config: foodshopTranslocoConfig(), loader: FoodShopTranslocoLoader }),
        { provide: ContactApiService, useValue: api },
      ],
    }).compileComponents();
    const service = TestBed.inject(TranslocoService);
    await firstValueFrom(service.load('fr'));
    service.setActiveLang('fr');
  });

  it('loads and renders an accessible CAPTCHA without exposing its answer', () => {
    const fixture = createFixture();
    const root: HTMLElement = fixture.nativeElement;
    const image = root.querySelector<HTMLImageElement>('.captcha img');
    const refresh = root.querySelector<HTMLButtonElement>('.captcha-refresh');

    expect(api.loadCaptcha).toHaveBeenCalledTimes(1);
    expect(image?.src).toContain('data:image/png;base64,iVBORw==');
    expect(image?.alt).toBe('Code de confirmation visuel');
    expect(image?.getAttribute('width')).toBe('240');
    expect(image?.getAttribute('height')).toBe('88');
    expect(refresh?.type).toBe('button');
    expect(refresh?.textContent).toContain('Nouveau code');
    expect(root.textContent).not.toContain(CAPTCHA.id);
    expect(root.textContent).toContain("La casse n'est pas prise en compte");
  });

  it('keeps the prerender state neutral until the first browser render', () => {
    const fixture = TestBed.createComponent(ContactPage);
    const page = fixture.componentInstance;

    expect(api.loadCaptcha).not.toHaveBeenCalled();
    expect(page.captchaId()).toBe('');
    expect(page.captchaImageSrc()).toBe('');
    expect(page.captchaLoading()).toBeFalse();

    fixture.detectChanges();
    TestBed.tick();
    fixture.detectChanges();
    expect(api.loadCaptcha).toHaveBeenCalledOnceWith();
    fixture.destroy();
  });

  it('validates the required six-character alphabet case-insensitively', () => {
    const answer = createFixture().componentInstance.form.controls.captchaAnswer;
    for (const invalid of ['', '2A7KQ', '2A7KQZ9', '2A7 QZ', '2A7KQO', '2A7KQI']) {
      answer.setValue(invalid);
      expect(answer.invalid).withContext(invalid).toBeTrue();
    }
    answer.setValue(' 2a7kqz ');
    expect(answer.valid).toBeTrue();
  });

  it('refreshes once while loading, clears only the answer and keeps the challenge on failure', () => {
    const pending = new Subject<ContactCaptcha>();
    const fixture = createFixture();
    const page = fixture.componentInstance;
    fillValid(page);
    api.loadCaptcha.and.returnValue(pending);

    page.loadCaptcha();
    page.loadCaptcha();
    expect(api.loadCaptcha).toHaveBeenCalledTimes(2);
    expect(page.captchaLoading()).toBeTrue();
    expect(page.form.controls.captchaAnswer.value).toBe('');
    expect(page.form.controls.lastName.value).toBe('Dupont');
    expect(page.captchaId()).toBe(CAPTCHA.id);

    pending.error(new Error('network detail'));
    fixture.detectChanges();
    expect(page.captchaId()).toBe(CAPTCHA.id);
    expect(fixture.nativeElement.querySelector('.captcha-load-error').textContent).not.toContain(
      'network detail',
    );
  });

  it('keeps a manually renewed CAPTCHA neutral without clearing business fields', () => {
    const fixture = createFixture();
    const page = fixture.componentInstance;
    fillValid(page);
    page.form.controls.captchaAnswer.markAsDirty();
    page.form.controls.captchaAnswer.markAsTouched();
    page.captchaBlurred();
    api.loadCaptcha.and.returnValue(of(CAPTCHA_B));

    (fixture.nativeElement.querySelector('.captcha-refresh') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(api.loadCaptcha).toHaveBeenCalledTimes(2);
    expect(page.captchaId()).toBe(CAPTCHA_B.id);
    expect(page.form.controls.lastName.value).toBe('Dupont');
    expect(page.form.controls.captchaAnswer.value).toBe('');
    expect(page.form.controls.captchaAnswer.pristine).toBeTrue();
    expect(page.form.controls.captchaAnswer.untouched).toBeTrue();
    expect(fixture.nativeElement.textContent).not.toContain('Code de confirmation requis.');
    expect(fixture.nativeElement.querySelector('#contact-captcha-answer[aria-invalid="true"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('#contact-captcha-error')).toBeNull();
  });

  it('disables sending while a CAPTCHA is loading or unavailable', () => {
    const pending = new Subject<ContactCaptcha>();
    api.loadCaptcha.and.returnValue(pending);
    const fixture = createFixture();
    fillValid(fixture.componentInstance);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('button[type="submit"]').disabled).toBeTrue();
    fixture.componentInstance.submit();
    expect(api.sendContact).not.toHaveBeenCalled();

    pending.error(new Error('offline'));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('button[type="submit"]').disabled).toBeTrue();
    expect(fixture.nativeElement.querySelector('.captcha-load-error[role="alert"]')).toBeTruthy();
  });

  it('maps the exact payload and normalizes the CAPTCHA answer to uppercase', () => {
    api.sendContact.and.returnValue(of({ message: 'Votre message a bien été envoyé.' }));
    const page = createFixture().componentInstance;
    fillValid(page);
    page.form.patchValue({ captchaAnswer: ' 2a7kqz ' });
    page.submit();

    expect(api.sendContact).toHaveBeenCalledOnceWith({
      company: 'Entreprise SA', last_name: 'Dupont', first_name: 'Jean',
      address: 'Rue Exemple 1', postal_locality: '1800 Vevey', phone: '+41 21 000 00 00',
      email: 'client@example.com', message: 'Bonjour', privacy_accepted: true,
      captcha_id: CAPTCHA.id, captcha_answer: '2A7KQZ',
    });
  });

  it('blocks invalid and duplicate submissions', () => {
    const response = new Subject<{ message: string }>();
    api.sendContact.and.returnValue(response);
    const fixture = createFixture();
    const page = fixture.componentInstance;
    page.submit();
    expect(api.sendContact).not.toHaveBeenCalled();
    fillValid(page);
    page.submit();
    page.submit();
    expect(api.sendContact).toHaveBeenCalledTimes(1);
    expect(page.submitting()).toBeTrue();
  });

  it('resets the whole form and obtains a fresh CAPTCHA after success', fakeAsync(() => {
    api.sendContact.and.returnValue(of({ message: 'Votre message a bien été envoyé.' }));
    const fixture = createFixture();
    const page = fixture.componentInstance;
    fillValid(page);
    page.submit();
    tick();
    fixture.detectChanges();

    expect(page.form.getRawValue()).toEqual(emptyForm());
    expect(api.loadCaptcha).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.querySelector('.success[role="status"]').textContent).toContain(
      'Votre message a bien été envoyé.',
    );
  }));

  for (const failure of [
    { status: 400, code: 'captcha_incorrect', message: 'Le code de confirmation est incorrect. Un nouveau code a été généré.' },
    { status: 410, code: 'captcha_expired', message: "Le code de confirmation n'est plus valide. Un nouveau code a été généré." },
  ]) {
    it(`renews and focuses the CAPTCHA after ${failure.code}`, fakeAsync(() => {
      api.sendContact.and.returnValue(httpError(failure.status, failure.code));
      const fixture = createFixture();
      const page = fixture.componentInstance;
      fillValid(page);
      page.form.controls.captchaAnswer.markAsDirty();
      page.form.controls.captchaAnswer.markAsTouched();
      page.captchaBlurred();
      api.loadCaptcha.and.returnValue(of(CAPTCHA_B));
      page.submit();
      tick();
      fixture.detectChanges();

      expect(page.form.controls.lastName.value).toBe('Dupont');
      expect(page.form.controls.captchaAnswer.value).toBe('');
      expect(page.form.controls.captchaAnswer.pristine).toBeTrue();
      expect(page.form.controls.captchaAnswer.untouched).toBeTrue();
      expect(page.captchaId()).toBe(CAPTCHA_B.id);
      expect(api.loadCaptcha).toHaveBeenCalledTimes(2);
      expect(fixture.nativeElement.querySelector('.feedback.error').textContent).toContain(failure.message);
      expect(fixture.nativeElement.textContent).not.toContain('Code de confirmation requis.');
      expect(fixture.nativeElement.querySelector('#contact-captcha-answer[aria-invalid="true"]')).toBeNull();
      expect(fixture.nativeElement.querySelector('#contact-captcha-error')).toBeNull();
      expect((document.activeElement as HTMLElement).id).toBe('contact-captcha-answer');
    }));
  }

  it('keeps the challenge and business form after the Contact rate limit', () => {
    api.sendContact.and.returnValue(httpError(429, 'rate_limit_exceeded'));
    const fixture = createFixture();
    const page = fixture.componentInstance;
    fillValid(page);
    page.submit();
    fixture.detectChanges();

    expect(page.captchaId()).toBe(CAPTCHA.id);
    expect(page.form.controls.captchaAnswer.value).toBe('2A7KQZ');
    expect(api.loadCaptcha).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('.feedback.error').textContent).toContain('Trop de messages');
  });

  it('invalidates the local challenge after captcha_unavailable and offers a retry', () => {
    api.sendContact.and.returnValue(httpError(503, 'captcha_unavailable'));
    const fixture = createFixture();
    const page = fixture.componentInstance;
    fillValid(page);
    page.submit();
    fixture.detectChanges();

    expect(page.form.controls.lastName.value).toBe('Dupont');
    expect(page.captchaId()).toBe('');
    expect(page.form.controls.captchaAnswer.value).toBe('');
    expect(api.loadCaptcha).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.querySelector('button[type="submit"]').disabled).toBeTrue();
    expect(fixture.nativeElement.querySelector('.captcha-refresh')).toBeTruthy();
  });

  for (const failure of [
    { status: 503, code: 'mail_delivery_failed', expected: 'Le message n’a pas pu être envoyé' },
    { status: 0, code: '', expected: 'Une erreur est survenue' },
  ]) {
    it(`renews a potentially consumed CAPTCHA after ${failure.code || 'a network error'}`, () => {
      api.sendContact.and.returnValue(httpError(failure.status, failure.code));
      const fixture = createFixture();
      const page = fixture.componentInstance;
      fillValid(page);
      page.form.controls.captchaAnswer.markAsDirty();
      page.form.controls.captchaAnswer.markAsTouched();
      page.captchaBlurred();
      page.submit();
      fixture.detectChanges();

      expect(page.form.controls.lastName.value).toBe('Dupont');
      expect(page.form.controls.captchaAnswer.value).toBe('');
      expect(page.form.controls.captchaAnswer.pristine).toBeTrue();
      expect(page.form.controls.captchaAnswer.untouched).toBeTrue();
      expect(api.loadCaptcha).toHaveBeenCalledTimes(2);
      expect(fixture.nativeElement.querySelector('.feedback.error').textContent).toContain(failure.expected);
      expect(fixture.nativeElement.textContent).not.toContain('Code de confirmation requis.');
    });
  }

  it('shows the required CAPTCHA error only after a new submit attempt', () => {
    const fixture = createFixture();
    const page = fixture.componentInstance;
    fillValid(page);
    page.form.controls.captchaAnswer.reset();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).not.toContain('Code de confirmation requis.');
    (fixture.nativeElement.querySelector('button[type="submit"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(api.sendContact).not.toHaveBeenCalled();
    expect(page.form.controls.captchaAnswer.touched).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain('Code de confirmation requis.');
  });

  it('focuses the first invalid field and links CAPTCHA help to its field', fakeAsync(() => {
    const fixture = createFixture();
    fixture.componentInstance.submit();
    fixture.detectChanges();
    tick();
    expect((document.activeElement as HTMLElement).id).toBe('contact-last-name');
    expect(fixture.nativeElement.querySelector('#contact-captcha-answer').getAttribute('aria-describedby'))
      .toContain('contact-captcha-help');
  }));

  it('renders the form and required CAPTCHA validation in every supported language', async () => {
    const service = TestBed.inject(TranslocoService);
    const fixture = createFixture();
    const expected = {
      fr: ['Votre message', 'Code de confirmation requis.', 'ENVOYER'],
      de: ['Ihre Nachricht', 'Bestätigungscode ist erforderlich.', 'SENDEN'],
      it: [
        'Il vostro messaggio',
        'Il codice di conferma è obbligatorio.',
        'Non fa distinzione tra maiuscole e minuscole.',
        'INVIA',
      ],
      en: ['Your message', 'Confirmation code is required.', 'SEND'],
    } as const;

    for (const [language, labels] of Object.entries(expected)) {
      await firstValueFrom(service.load(language));
      service.setActiveLang(language);
      fixture.componentInstance.form.controls.captchaAnswer.reset();
      fixture.componentInstance.submit();
      fixture.detectChanges();
      const text = fixture.nativeElement.textContent;
      for (const label of labels) expect(text).withContext(language).toContain(label);
      expect(text).withContext(language).not.toContain('contact.');
    }
  });

  it('localizes success from an Angular key and ignores the backend message in every language', async () => {
    const service = TestBed.inject(TranslocoService);
    const expected = {
      fr: 'Votre message a bien été envoyé.',
      de: 'Ihre Nachricht wurde erfolgreich gesendet.',
      it: 'Il vostro messaggio è stato inviato correttamente.',
      en: 'Your message has been sent successfully.',
    } as const;

    for (const [language, message] of Object.entries(expected)) {
      await firstValueFrom(service.load(language));
      service.setActiveLang(language);
      api.sendContact.and.returnValue(of({ message: 'MESSAGE BACKEND À IGNORER' }));
      const fixture = createFixture();
      fillValid(fixture.componentInstance);
      fixture.componentInstance.submit();
      fixture.detectChanges();
      expect(fixture.nativeElement.querySelector('.feedback.success').textContent).toContain(message);
      expect(fixture.nativeElement.textContent).not.toContain('MESSAGE BACKEND À IGNORER');
      fixture.destroy();
    }
  });

  it('localizes CAPTCHA backend errors in every language', async () => {
    const service = TestBed.inject(TranslocoService);
    const expected = {
      fr: 'Le code de confirmation est incorrect. Un nouveau code a été généré.',
      de: 'Der Bestätigungscode ist falsch. Ein neuer Code wurde erstellt.',
      it: 'Il codice di conferma non è corretto. È stato generato un nuovo codice.',
      en: 'The confirmation code is incorrect. A new code has been generated.',
    } as const;

    for (const [language, message] of Object.entries(expected)) {
      await firstValueFrom(service.load(language));
      service.setActiveLang(language);
      api.sendContact.and.returnValue(httpError(400, 'captcha_incorrect'));
      api.loadCaptcha.and.returnValue(of(CAPTCHA_B));
      const fixture = createFixture();
      fillValid(fixture.componentInstance);
      fixture.componentInstance.submit();
      fixture.detectChanges();
      expect(fixture.nativeElement.querySelector('.feedback.error').textContent).toContain(message);
      fixture.destroy();
    }
  });

  it('renders every Contact and CAPTCHA error key in every supported language', async () => {
    const service = TestBed.inject(TranslocoService);
    const fixture = createFixture();
    const keys = [
      'contact.captcha.incorrect',
      'contact.captcha.expired',
      'contact.captcha.unavailable',
      'contact.feedback.unavailable',
      'contact.feedback.rateLimit',
      'contact.feedback.generic',
    ];

    for (const language of ['fr', 'de', 'it', 'en']) {
      await firstValueFrom(service.load(language));
      service.setActiveLang(language);
      for (const key of keys) {
        fixture.componentInstance.error.set(key);
        fixture.detectChanges();
        const rendered = fixture.nativeElement.querySelector('.feedback.error').textContent.trim();
        expect(rendered).withContext(`${language}:${key}`).not.toBe('');
        expect(rendered).withContext(`${language}:${key}`).not.toBe(key);
      }
    }
  });
});

function createFixture() {
  const fixture = TestBed.createComponent(ContactPage);
  fixture.detectChanges();
  TestBed.tick();
  fixture.detectChanges();
  return fixture;
}

function fillValid(page: ContactPage): void {
  page.form.setValue({
    company: 'Entreprise SA', lastName: 'Dupont', firstName: 'Jean', address: 'Rue Exemple 1',
    postalLocality: '1800 Vevey', phone: '+41 21 000 00 00', email: 'client@example.com',
    message: 'Bonjour', captchaAnswer: '2A7KQZ', privacyAccepted: true,
  });
}

function emptyForm() {
  return {
    company: '', lastName: '', firstName: '', address: '', postalLocality: '', phone: '',
    email: '', message: '', captchaAnswer: '', privacyAccepted: false,
  };
}

function httpError(status: number, code: string) {
  return throwError(
    () => new HttpErrorResponse({ status, error: { error: { code, message: 'technical detail' } } }),
  );
}
