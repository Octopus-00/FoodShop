import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { ContactRequest } from './contact-api.models';
import { ContactApiService } from './contact-api.service';

describe('ContactApiService', () => {
  it('posts the exact public Contact payload', () => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    const request: ContactRequest = {
      company: 'Food Client SA',
      last_name: 'Dupont',
      first_name: 'Jean',
      address: 'Rue Exemple 1',
      postal_locality: '1800 Vevey',
      phone: '+41 21 000 00 00',
      email: 'Jean.Dupont@example.com',
      message: 'Bonjour été',
      privacy_accepted: true,
    };
    let message = '';

    TestBed.inject(ContactApiService).sendContact(request).subscribe((response) => {
      message = response.message;
    });
    const http = TestBed.inject(HttpTestingController);
    const pending = http.expectOne('/contact');
    expect(pending.request.method).toBe('POST');
    expect(pending.request.body).toEqual(request);
    expect(Object.keys(pending.request.body)).toEqual([
      'company',
      'last_name',
      'first_name',
      'address',
      'postal_locality',
      'phone',
      'email',
      'message',
      'privacy_accepted',
    ]);
    pending.flush({ message: 'Votre message a bien été envoyé.' }, { status: 202, statusText: 'Accepted' });

    expect(message).toBe('Votre message a bien été envoyé.');
    http.verify();
  });
});
