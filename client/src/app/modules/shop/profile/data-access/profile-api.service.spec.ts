import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { ProfileApiService } from './profile-api.service';

describe('ProfileApiService', () => {
  it('gets and maps only the current profile', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const service = TestBed.inject(ProfileApiService);
    const http = TestBed.inject(HttpTestingController);
    let email = '';
    service.getProfile().subscribe((profile) => (email = profile.email));
    const request = http.expectOne('/profile');
    expect(request.request.method).toBe('GET');
    expect(request.request.body).toBeNull();
    expect(request.request.params.keys()).toEqual([]);
    request.flush({
      customer_number: null,
      first_name: 'Ada',
      last_name: 'Lovelace',
      email: 'Ada@Example.invalid',
      phone: null,
      address: null,
      postal_code: null,
      locality: null,
      country: null,
    });
    expect(email).toBe('Ada@Example.invalid');
    http.verify();
  });
});
