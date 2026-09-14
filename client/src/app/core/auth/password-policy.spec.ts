import { FormControl } from '@angular/forms';
import { passwordPolicyValidator } from './password-policy';

describe('passwordPolicyValidator', () => {
  const validator = passwordPolicyValidator();

  it('counts Unicode code points like the Go policy', () => {
    expect(validator(new FormControl('😀😀😀😀😀😀😀', { nonNullable: true }))).toEqual({ passwordTooShort: true });
    expect(validator(new FormControl('😀😀😀😀😀😀😀😀', { nonNullable: true }))).toBeNull();
  });

  it('preserves whitespace and enforces the UTF-8 byte ceiling', () => {
    expect(validator(new FormControl('  pass  ', { nonNullable: true }))).toBeNull();
    expect(validator(new FormControl('é'.repeat(512), { nonNullable: true }))).toBeNull();
    expect(validator(new FormControl(`${'é'.repeat(512)}a`, { nonNullable: true }))).toEqual({ passwordTooLong: true });
  });
});
