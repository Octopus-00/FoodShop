import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminSellerSettingsApiService } from './admin-seller-settings-api.service';

describe('AdminSellerSettingsApiService', () => {
  let api: AdminSellerSettingsApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(AdminSellerSettingsApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('maps settings and sends the exact optimistic PUT', () => {
    const body = {
      legal_name: 'FOODSHOP SARL', address: 'Rue 1', postal_code: '1800', locality: 'Vevey',
      country: 'Suisse', uid: null, vat_number: null, email: 'info@foodshop.ch', phone: '021',
      expected_updated_at: '2026-09-07T10:00:00.123456Z',
    };
    api.update(body).subscribe((result) => expect(result.updatedAt).toBe('2026-09-08T00:00:00Z'));
    const request = http.expectOne('/admin/settings/seller');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual(body);
    request.flush(dto('2026-09-08T00:00:00Z'));
  });

  it('uploads one multipart file, deletes and versions the preview URL', () => {
    const file = new File(['png'], '../../logo.png', { type: 'image/png' });
    api.uploadLogo(file).subscribe((settings) => {
      expect(settings.logoUrl).toBe('/api/admin/settings/seller/logo');
    });
    let request = http.expectOne('/admin/settings/seller/logo');
    expect(request.request.method).toBe('PUT');
    expect((request.request.body as FormData).get('file')).toBe(file);
    expect(request.request.headers.has('Content-Type')).toBeFalse();
    request.flush(dto('2026-09-08T00:00:00Z', true));

    api.deleteLogo().subscribe();
    request = http.expectOne('/admin/settings/seller/logo');
    expect(request.request.method).toBe('DELETE');
    request.flush(null);

    expect(api.logoURL({ legalName:'x',address:'x',postalCode:'x',locality:'x',country:'x',uid:null,
      vatNumber:null,email:'x@y.ch',phone:'x',hasLogo:true,logoUrl:'/admin/settings/seller/logo',updatedAt:'a+b' }))
      .toBe('/api/admin/settings/seller/logo?v=a%2Bb');
  });
});

function dto(updated_at: string, has_logo = false) {
  return { legal_name:'FOODSHOP SARL',address:'Place de l’ancien-port 4',postal_code:'1800',locality:'Vevey',
    country:'Suisse',uid:null,vat_number:null,email:'info@foodshop.ch',phone:'021 345 67 89',has_logo,
    logo_url:has_logo?'/admin/settings/seller/logo':null,updated_at };
}
