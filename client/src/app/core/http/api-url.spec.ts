import { apiUrl, isBackendApiPath, stripApiPrefix } from './api-url';

describe('apiUrl', () => {
  it('prefixes every browser-facing backend namespace', () => {
    expect(apiUrl('/auth/me')).toBe('/api/auth/me');
    expect(apiUrl('/admin/orders')).toBe('/api/admin/orders');
    expect(apiUrl('/catalog/products/42/image')).toBe('/api/catalog/products/42/image');
    expect(apiUrl('/contact')).toBe('/api/contact');
    expect(apiUrl('orders/7/invoice/pdf?download=1')).toBe('/api/orders/7/invoice/pdf?download=1');
    expect(apiUrl('/profile')).toBe('/api/profile');
    expect(apiUrl('/shop/company-status')).toBe('/api/shop/company-status');
  });

  it('does not double-prefix an API URL', () => {
    expect(apiUrl('/api/auth/me')).toBe('/api/auth/me');
    expect(apiUrl('/api/admin/orders?limit=40')).toBe('/api/admin/orders?limit=40');
  });

  it('rejects Angular navigation routes and static assets outside API construction', () => {
    expect(() => apiUrl('/login')).toThrowError(TypeError);
    expect(() => apiUrl('/brand/logo.svg')).toThrowError(TypeError);
    expect(() => apiUrl('/api/assets/config.json')).toThrowError(TypeError);
  });

  it('recognizes prefixed and unprefixed backend paths for security interceptors', () => {
    expect(isBackendApiPath('/admin/orders')).toBeTrue();
    expect(isBackendApiPath('/api/admin/orders')).toBeTrue();
    expect(isBackendApiPath('/administer')).toBeFalse();
    expect(stripApiPrefix('/api/auth/login')).toBe('/auth/login');
  });
});
