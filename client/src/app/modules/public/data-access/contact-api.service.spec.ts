import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import { ContactRequest } from './contact-api.models';
import { ContactApiService } from './contact-api.service';

const CAPTCHA_ID = 'A'.repeat(43);
const PNG = new Blob([new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10])], { type: 'image/png' });

describe('ContactApiService', () => {
  let service: ContactApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(ContactApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('loads the PNG challenge from the unprefixed PROD-01 backend path', async () => {
    const result = firstValueFrom(service.loadCaptcha());
    const pending = http.expectOne('/contact/captcha');
    expect(pending.request.method).toBe('GET');
    expect(pending.request.responseType).toBe('blob');
    pending.flush(PNG, {
      headers: {
        'Content-Type': 'image/png',
        'X-FoodShop-Captcha-ID': CAPTCHA_ID,
        'X-FoodShop-Captcha-Expires-In': '300',
      },
    });

    await expectAsync(result).toBeResolvedTo({
      id: CAPTCHA_ID,
      imageSrc: 'data:image/png;base64,iVBORw0KGgo=',
      expiresInSeconds: 300,
    });
  });

  for (const invalid of [
    { name: 'missing body', body: null, type: 'image/png', id: CAPTCHA_ID, expires: '300' },
    { name: 'wrong content type', body: PNG, type: 'image/jpeg', id: CAPTCHA_ID, expires: '300' },
    { name: 'malformed ID', body: PNG, type: 'image/png', id: 'not/an/id', expires: '300' },
    { name: 'missing expiry', body: PNG, type: 'image/png', id: CAPTCHA_ID, expires: '' },
    { name: 'invalid expiry', body: PNG, type: 'image/png', id: CAPTCHA_ID, expires: '-1' },
    {
      name: 'invalid PNG bytes',
      body: new Blob(['not png'], { type: 'image/png' }),
      type: 'image/png',
      id: CAPTCHA_ID,
      expires: '300',
    },
  ]) {
    it(`rejects an invalid CAPTCHA response: ${invalid.name}`, async () => {
      const result = firstValueFrom(service.loadCaptcha());
      const pending = http.expectOne('/contact/captcha');
      pending.flush(invalid.body, {
        headers: {
          'Content-Type': invalid.type,
          'X-FoodShop-Captcha-ID': invalid.id,
          'X-FoodShop-Captcha-Expires-In': invalid.expires,
        },
      });

      await expectAsync(result).toBeRejectedWithError('Invalid CAPTCHA response');
    });
  }

  it('posts the exact public Contact payload including the CAPTCHA proof', () => {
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
      captcha_id: CAPTCHA_ID,
      captcha_answer: '2A7KQZ',
    };

    service.sendContact(request).subscribe();
    const pending = http.expectOne('/contact');
    expect(pending.request.method).toBe('POST');
    expect(pending.request.body).toEqual(request);
    expect(pending.request.url).not.toContain('/api/');
    pending.flush({ message: 'Votre message a bien été envoyé.' }, { status: 202, statusText: 'Accepted' });
  });
});
