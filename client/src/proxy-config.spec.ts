import proxyConfig, { shouldServeAngular } from '../proxy.conf.mjs';

describe('development proxy', () => {
  it('forwards the read-only Shop profile API to Go', () => {
    expect(proxyConfig['/profile']).toEqual({
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
    });
  });

  it('forwards only the two Shop APIs so Angular Shop routes keep their hard-refresh fallback', () => {
    const target = {
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
    };
    expect(proxyConfig['/shop/company-status']).toEqual(target);
    expect(proxyConfig['/shop/employee-companies']).toEqual(target);
    expect(Object.prototype.hasOwnProperty.call(proxyConfig, '/shop')).toBeFalse();
  });

  it('proxies only POST /contact while keeping its document navigation in Angular', () => {
    const context = '^/contact(?:\\?.*)?$';
    const contact = proxyConfig[context];

    expect(contact).toBeTruthy();
    expect(contact.target).toBe('http://localhost:8080');
    expect(new RegExp(context).test('/contact')).toBeTrue();
    expect(new RegExp(context).test('/contact?source=footer')).toBeTrue();
    expect(new RegExp(context).test('/contact/anything')).toBeFalse();
    expect(contact.bypass?.({ method: 'POST', url: '/contact', headers: {} })).toBeUndefined();
    expect(
      contact.bypass?.({
        method: 'GET',
        url: '/contact',
        headers: { accept: 'text/html,application/xhtml+xml' },
      }),
    ).toBe('/index.html');
    expect(
      contact.bypass?.({ method: 'GET', url: '/contact', headers: { accept: 'application/json' } }),
    ).toBe('/contact');
  });

  it('serves Admin document navigations through Angular without bypassing Admin API calls', () => {
    expect(shouldServeAngular({ method: 'GET', url: '/admin/inconnu', headers: { accept: 'text/html' } })).toBeTrue();
    expect(shouldServeAngular({ method: 'GET', url: '/admin/users', headers: { accept: 'application/json, text/plain, */*' } })).toBeFalse();
    expect(shouldServeAngular({ method: 'POST', url: '/admin/users', headers: { accept: 'text/html' } })).toBeFalse();
  });

  it('keeps direct Invoice PDF downloads proxied to Go', () => {
    expect(shouldServeAngular({
      method: 'GET',
      url: '/admin/orders/9007199254740993/invoice/pdf',
      headers: { accept: 'text/html,application/xhtml+xml,*/*' },
    })).toBeFalse();
  });
});
