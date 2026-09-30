import { HttpClient, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { from, Observable, switchMap } from 'rxjs';

import { ContactCaptcha, ContactRequest, ContactResponse } from './contact-api.models';

const CAPTCHA_ID_PATTERN = /^[A-Za-z0-9_-]{43}$/;

@Injectable({ providedIn: 'root' })
export class ContactApiService {
  private readonly http = inject(HttpClient);

  sendContact(request: ContactRequest): Observable<ContactResponse> {
    return this.http.post<ContactResponse>('/contact', request);
  }

  loadCaptcha(): Observable<ContactCaptcha> {
    return this.http
      .get('/contact/captcha', { observe: 'response', responseType: 'blob' })
      .pipe(switchMap((response) => from(toCaptcha(response))));
  }
}

async function toCaptcha(response: HttpResponse<Blob>): Promise<ContactCaptcha> {
  const body = response.body;
  const contentType = response.headers.get('Content-Type')?.split(';', 1)[0].trim().toLowerCase();
  const id = response.headers.get('X-FoodShop-Captcha-ID')?.trim() ?? '';
  const expiresHeader = response.headers.get('X-FoodShop-Captcha-Expires-In')?.trim() ?? '';
  const expiresInSeconds = Number(expiresHeader);

  if (
    !body ||
    body.size === 0 ||
    contentType !== 'image/png' ||
    (body.type !== '' && body.type.toLowerCase() !== 'image/png') ||
    !CAPTCHA_ID_PATTERN.test(id) ||
    !/^\d+$/.test(expiresHeader) ||
    !Number.isSafeInteger(expiresInSeconds) ||
    expiresInSeconds <= 0
  ) {
    throw new Error('Invalid CAPTCHA response');
  }

  const bytes = new Uint8Array(await body.arrayBuffer());
  const pngSignature = [137, 80, 78, 71, 13, 10, 26, 10];
  if (bytes.length < pngSignature.length || pngSignature.some((byte, index) => bytes[index] !== byte)) {
    throw new Error('Invalid CAPTCHA response');
  }
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);

  return {
    id,
    imageSrc: `data:image/png;base64,${btoa(binary)}`,
    expiresInSeconds,
  };
}
