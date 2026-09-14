import { consumePasswordTokenFragment, PasswordFragmentWindow } from './password-token-fragment.service';

describe('consumePasswordTokenFragment', () => {
  it('reads the token once and replaces the current history entry without the fragment', () => {
    const replaced: string[] = [];
    const window: PasswordFragmentWindow = {
      location: { hash: '#token=secret-token', pathname: '/set-password', search: '' },
      history: { state: { navigation: 1 }, replaceState: (_state, _title, url) => replaced.push(String(url)) },
    };
    expect(consumePasswordTokenFragment(window)).toBe('secret-token');
    expect(replaced).toEqual(['/set-password']);
  });

  it('rejects absent, duplicate, or augmented fragments and always clears the URL', () => {
    for (const hash of ['', '#token=', '#token=a&token=b', '#token=a&extra=b']) {
      let replaced = '';
      const window: PasswordFragmentWindow = {
        location: { hash, pathname: '/reset-password', search: '?source=mail' },
        history: { state: null, replaceState: (_state, _title, url) => replaced = String(url) },
      };
      expect(consumePasswordTokenFragment(window)).toBeNull();
      expect(replaced).toBe('/reset-password?source=mail');
    }
  });
});
