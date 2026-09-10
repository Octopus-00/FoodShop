import proxyConfig from '../proxy.conf.json';

describe('development proxy', () => {
  it('forwards the authoritative Company Shop status API to Go', () => {
    expect(proxyConfig['/shop']).toEqual({
      target: 'http://localhost:8080',
      secure: false,
      changeOrigin: false,
    });
  });
});
