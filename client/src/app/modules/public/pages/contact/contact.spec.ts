import { HttpErrorResponse } from '@angular/common/http';
import { fakeAsync, TestBed, tick } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';

import { ContactApiService } from '../../data-access/contact-api.service';
import { ContactPage } from './contact';

// Virtual time advances scheduled focus and submission states immediately, avoiding waits on real browser tasks.
describe('ContactPage', () => {
  let api: jasmine.SpyObj<ContactApiService>;

  beforeEach(async () => {
    api = jasmine.createSpyObj<ContactApiService>('ContactApiService', ['sendContact']);
    await TestBed.configureTestingModule({
      imports: [ContactPage],
      providers: [provideRouter([]), { provide: ContactApiService, useValue: api }],
    }).compileComponents();
  });

  it('renders every labelled native control and the accessible privacy checkbox', () => {
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();
    const element: HTMLElement = fixture.nativeElement;

    for (const [id, label] of [
      ['contact-company', 'Entreprise'],
      ['contact-last-name', 'Nom'],
      ['contact-first-name', 'Prénom'],
      ['contact-address', 'Adresse'],
      ['contact-postal-locality', 'NPA / Localité'],
      ['contact-phone', 'Téléphone'],
      ['contact-email', 'E-mail'],
      ['contact-message', 'Votre message'],
      ['contact-privacy', 'protection des données'],
    ]) {
      const control = element.querySelector(`#${id}`);
      const associatedLabel = element.querySelector(`label[for="${id}"]`);
      expect(control).withContext(id).toBeTruthy();
      expect(associatedLabel?.textContent).withContext(id).toContain(label);
    }
    expect(element.querySelector('textarea#contact-message')).toBeTruthy();
    expect(element.querySelector('input#contact-privacy[type="checkbox"]')).toBeTruthy();
    expect(element.querySelector('button[type="submit"]')?.textContent).toContain('ENVOYER');
  });

  it('does not impose UTF-16 maxlength restrictions on Unicode-limited controls', () => {
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();

    for (const id of [
      'contact-company',
      'contact-last-name',
      'contact-first-name',
      'contact-address',
      'contact-postal-locality',
      'contact-phone',
      'contact-email',
      'contact-message',
    ]) {
      expect(fixture.nativeElement.querySelector(`#${id}`)?.hasAttribute('maxlength'))
        .withContext(id)
        .toBeFalse();
    }
  });

  it('rejects required, whitespace, email, length and privacy errors without posting', () => {
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();
    const page = fixture.componentInstance;
    page.form.patchValue({
      lastName: '   ',
      firstName: 'a'.repeat(101),
      address: '',
      postalLocality: '   ',
      email: 'invalid',
      message: '\n\t',
      privacyAccepted: false,
    });

    page.submit();
    fixture.detectChanges();

    expect(api.sendContact).not.toHaveBeenCalled();
    expect(fixture.nativeElement.textContent).toContain('Nom requis.');
    expect(fixture.nativeElement.textContent).toContain('Prénom limité à 100 caractères.');
    expect(fixture.nativeElement.textContent).toContain('Adresse requise.');
    expect(fixture.nativeElement.textContent).toContain('NPA / Localité requis.');
    expect(fixture.nativeElement.textContent).toContain('E-mail invalide.');
    expect(fixture.nativeElement.textContent).toContain('Message requis.');
    expect(fixture.nativeElement.textContent).toContain('Vous devez accepter');
  });

  it('focuses the first invalid field after a rejected submit', fakeAsync(() => {
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();

    fixture.componentInstance.submit();
    fixture.detectChanges();
    tick();

    expect((document.activeElement as HTMLElement).id).toBe('contact-last-name');
  }));

  it('accepts optional fields and maps the exact snake-case payload without changing message Unicode', () => {
    api.sendContact.and.returnValue(of({ message: 'Votre message a bien été envoyé.' }));
    const fixture = TestBed.createComponent(ContactPage);
    const page = fixture.componentInstance;
    fixture.detectChanges();
    page.form.setValue({
      company: '   ',
      lastName: ' Dupont ',
      firstName: ' Jean ',
      address: ' Rue Exemple 1 ',
      postalLocality: ' 1800 Vevey ',
      phone: '',
      email: ' Client@Example.com ',
      message: '  Bonjour été 🌿  ',
      privacyAccepted: true,
    });

    page.submit();

    expect(api.sendContact).toHaveBeenCalledOnceWith({
      company: '',
      last_name: 'Dupont',
      first_name: 'Jean',
      address: 'Rue Exemple 1',
      postal_locality: '1800 Vevey',
      phone: '',
      email: 'Client@Example.com',
      message: '  Bonjour été 🌿  ',
      privacy_accepted: true,
    });
  });

  it('blocks duplicate submission while pending', () => {
    const response = new Subject<{ message: string }>();
    api.sendContact.and.returnValue(response);
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();
    fillValid(fixture.componentInstance);

    fixture.componentInstance.submit();
    fixture.componentInstance.submit();
    fixture.detectChanges();

    expect(api.sendContact).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.submitting()).toBeTrue();
    expect(fixture.nativeElement.querySelector('button').disabled).toBeTrue();
    expect(fixture.nativeElement.querySelector('[role="status"]').textContent).toContain('Envoi en cours');
  });

  it('shows success, resets every field and does not navigate', fakeAsync(() => {
    api.sendContact.and.returnValue(of({ message: 'Votre message a bien été envoyé.' }));
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();
    fillValid(fixture.componentInstance);

    fixture.componentInstance.submit();
    tick();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.success[role="status"]').textContent).toContain(
      'Votre message a bien été envoyé.',
    );
    expect(fixture.componentInstance.form.getRawValue()).toEqual({
      company: '',
      lastName: '',
      firstName: '',
      address: '',
      postalLocality: '',
      phone: '',
      email: '',
      message: '',
      privacyAccepted: false,
    });
    expect(location.pathname).not.toBe('/login');
  }));

  for (const failure of [
    { status: 429, message: 'Trop de messages ont été envoyés. Veuillez réessayer plus tard.' },
    {
      status: 503,
      message: 'Le message n’a pas pu être envoyé pour le moment. Veuillez réessayer plus tard.',
    },
    { status: 500, message: 'Une erreur est survenue lors de l’envoi du message.' },
  ]) {
    it(`keeps the form and allows retry after HTTP ${failure.status}`, () => {
      api.sendContact.and.returnValue(
        throwError(() => new HttpErrorResponse({ status: failure.status, error: 'technical detail' })),
      );
      const fixture = TestBed.createComponent(ContactPage);
      fixture.detectChanges();
      fillValid(fixture.componentInstance);

      fixture.componentInstance.submit();
      fixture.detectChanges();

      expect(fixture.nativeElement.querySelector('[role="alert"]').textContent).toContain(failure.message);
      expect(fixture.nativeElement.textContent).not.toContain('technical detail');
      expect(fixture.componentInstance.form.controls.lastName.value).toBe('Dupont');
      expect(fixture.componentInstance.submitting()).toBeFalse();
      expect(fixture.nativeElement.querySelector('button').disabled).toBeFalse();
      fixture.componentInstance.submit();
      expect(api.sendContact).toHaveBeenCalledTimes(2);
    });
  }

  it('accepts exactly 2000 non-BMP message characters and rejects 2001 through the DOM', () => {
    const fixture = TestBed.createComponent(ContactPage);
    fixture.detectChanges();
    const textarea: HTMLTextAreaElement = fixture.nativeElement.querySelector('#contact-message');
    const message = fixture.componentInstance.form.controls.message;

    textarea.value = '🌿'.repeat(2000);
    textarea.dispatchEvent(new Event('input'));
    expect(message.value).toBe('🌿'.repeat(2000));
    expect(message.valid).toBeTrue();

    textarea.value = '🌿'.repeat(2001);
    textarea.dispatchEvent(new Event('input'));
    expect(message.hasError('maxlength')).toBeTrue();
  });

  it('accepts 100 non-BMP last-name characters and rejects 101', () => {
    const fixture = TestBed.createComponent(ContactPage);
    const lastName = fixture.componentInstance.form.controls.lastName;

    lastName.setValue('🌿'.repeat(100));
    expect(lastName.valid).toBeTrue();

    lastName.setValue('🌿'.repeat(101));
    expect(lastName.hasError('maxlength')).toBeTrue();
  });
});

function fillValid(page: ContactPage): void {
  page.form.setValue({
    company: 'Entreprise SA',
    lastName: 'Dupont',
    firstName: 'Jean',
    address: 'Rue Exemple 1',
    postalLocality: '1800 Vevey',
    phone: '+41 21 000 00 00',
    email: 'client@example.com',
    message: 'Bonjour',
    privacyAccepted: true,
  });
}
