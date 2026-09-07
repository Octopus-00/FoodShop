import { readCookieValue } from './cookie.util';

describe('readCookieValue', () => {
  it('should read an exact cookie among multiple values and spaces', () => {
    expect(readCookieValue('theme=light; foodshop_csrf=TOKEN-A; language=fr', 'foodshop_csrf')).toBe(
      'TOKEN-A',
    );
  });

  it('should return null when the cookie is absent', () => {
    expect(readCookieValue('theme=light', 'foodshop_csrf')).toBeNull();
  });

  it('should preserve an empty cookie value', () => {
    expect(readCookieValue('foodshop_csrf=', 'foodshop_csrf')).toBe('');
  });

  it('should match neither a prefixed nor a suffixed name', () => {
    const cookies = 'my_foodshop_csrf=PREFIX; foodshop_csrf_other=SUFFIX';
    expect(readCookieValue(cookies, 'foodshop_csrf')).toBeNull();
  });

  it('should reject duplicate cookies with the same exact name', () => {
    expect(readCookieValue('foodshop_csrf=TOKEN-A; foodshop_csrf=TOKEN-B', 'foodshop_csrf')).toBeNull();
  });

  it('should support the production CSRF cookie name', () => {
    expect(readCookieValue('__Host-foodshop_csrf=PRODUCTION-TOKEN', '__Host-foodshop_csrf')).toBe(
      'PRODUCTION-TOKEN',
    );
  });

  it('should preserve the wire representation without arbitrary decoding', () => {
    expect(readCookieValue('foodshop_csrf=TOKEN%2DA', 'foodshop_csrf')).toBe('TOKEN%2DA');
  });
});
