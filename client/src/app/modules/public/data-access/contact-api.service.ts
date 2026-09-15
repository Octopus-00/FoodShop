import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

import { ContactRequest, ContactResponse } from './contact-api.models';

@Injectable({ providedIn: 'root' })
export class ContactApiService {
  private readonly http = inject(HttpClient);

  sendContact(request: ContactRequest): Observable<ContactResponse> {
    return this.http.post<ContactResponse>('/contact', request);
  }
}
