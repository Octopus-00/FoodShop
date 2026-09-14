import proxyConfig from '../proxy.conf.json';

describe('development proxy', () => {
  it('forwards the read-only Shop profile API to Go', () => {
    expect(proxyConfig['/profile']).toEqual({
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
    });
  });

  it('forwards the authoritative Company Shop status API to Go', () => {
    expect(proxyConfig['/shop']).toEqual({
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
    });
  });
});
