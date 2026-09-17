import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { CartLine } from '../models/cart.models';
import { CartValidationApiService } from './cart-validation-api.service';

describe('CartValidationApiService', () => {
  let service: CartValidationApiService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    service = TestBed.inject(CartValidationApiService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('posts only product IDs and quantities for an Individual', () => {
    service.validate([line('9007199254740993', '2')], null).subscribe();
    const pending = http.expectOne('/catalog/cart/validate');
    expect(pending.request.method).toBe('POST');
    expect(pending.request.body).toEqual({
      items: [{ product_id: '9007199254740993', quantity: '2' }],
    });
    expect(pending.request.params.keys()).toEqual([]);
    pending.flush({ items: [], unavailable_product_ids: ['9007199254740993'] });
  });

  it('preserves the exact Employee Company context', () => {
    service.validate([line('7', '1')], '9223372036854775807').subscribe();
    const pending = http.expectOne(
      '/catalog/cart/validate?company_id=9223372036854775807',
    );
    expect(pending.request.params.getAll('company_id')).toEqual(['9223372036854775807']);
    pending.flush({ items: [], unavailable_product_ids: ['7'] });
  });
});

function line(productId: string, quantity: string): CartLine {
  return {
    productId, reference: 'P', name: 'Produit', unit: 'KG', weightKg: '1.000', quantity, imageUrl: '',
    effectiveNetCents: 100, effectiveGrossCents: 103, isPromotional: false,
  };
}
