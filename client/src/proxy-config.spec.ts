import proxyConfig from '../proxy.conf.json';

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
});
