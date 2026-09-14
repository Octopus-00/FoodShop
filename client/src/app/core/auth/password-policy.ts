import { AbstractControl, ValidationErrors, ValidatorFn } from '@angular/forms';

export const MINIMUM_PASSWORD_RUNES = 8;
export const MAXIMUM_PASSWORD_BYTES = 1024;

export function passwordPolicyValidator(): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => {
    const password = control.value;
    const runeCount = Array.from(password).length;
    const byteCount = new TextEncoder().encode(password).length;
    if (runeCount < MINIMUM_PASSWORD_RUNES) return { passwordTooShort: true };
    if (byteCount > MAXIMUM_PASSWORD_BYTES) return { passwordTooLong: true };
    return null;
  };
}
