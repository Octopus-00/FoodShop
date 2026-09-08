import { Component, ElementRef, inject, signal, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors, ValidatorFn, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { Router, RouterLink } from '@angular/router';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminCreatableUserRole, AdminCreateUserRequest } from '../../data-access/admin-users-api.models';

@Component({
  selector: 'app-admin-user-create',
  imports: [ReactiveFormsModule, MatButtonModule, RouterLink],
  templateUrl: './admin-user-create.html',
  styleUrl: './admin-user-create.scss',
})
export class AdminUserCreatePage {
  private readonly api = inject(AdminUsersApiService);
  private readonly router = inject(Router);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };

  readonly saving = signal(false);
  readonly error = signal('');
  readonly roles: readonly { value: AdminCreatableUserRole; label: string }[] = [
    { value: 'USER', label: 'Client particulier' },
    { value: 'EMPLOYEE', label: 'Employé' },
    { value: 'ADMIN', label: 'Administrateur' },
  ];
  readonly form = new FormGroup({
    role: new FormControl<AdminCreatableUserRole>('USER', { nonNullable: true, validators: Validators.required }),
    customerNumber: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50) }),
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255), noOuterWhitespace] }),
    password: new FormControl('', { nonNullable: true, validators: passwordLength }),
    firstName: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    lastName: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    phone: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50) }),
    address: new FormControl('', { nonNullable: true }),
    postalCode: new FormControl('', { nonNullable: true }),
    locality: new FormControl('', { nonNullable: true }),
    country: new FormControl('', { nonNullable: true }),
  });

  constructor() {
    this.form.controls.address.setValidators(addressText(255, () => this.addressRequired()));
    this.form.controls.postalCode.setValidators(addressText(20, () => this.addressRequired()));
    this.form.controls.locality.setValidators(addressText(100, () => this.addressRequired()));
    this.form.controls.country.setValidators(addressText(100, () => this.addressRequired()));
    for (const control of [this.form.controls.address, this.form.controls.postalCode, this.form.controls.locality, this.form.controls.country]) {
      control.updateValueAndValidity({ emitEvent: false });
    }
    this.form.controls.role.valueChanges.subscribe(() => {
      for (const control of [this.form.controls.address, this.form.controls.postalCode, this.form.controls.locality, this.form.controls.country]) {
        control.updateValueAndValidity({ emitEvent: false });
      }
    });
  }

  addressRequired(): boolean { return this.form.controls.role.value === 'USER'; }

  submit(): void {
    if (this.saving()) return;
    this.error.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }
    const value = this.form.getRawValue();
    const input: AdminCreateUserRequest = {
      role: value.role,
      customer_type: 'INDIVIDUAL',
      customer_number: nullable(value.customerNumber),
      email: value.email,
      password: value.password,
      first_name: value.firstName.trim(),
      last_name: value.lastName.trim(),
      phone: nullable(value.phone),
      address: nullable(value.address),
      postal_code: nullable(value.postalCode),
      locality: nullable(value.locality),
      country: nullable(value.country),
    };
    this.saving.set(true);
    this.api.createUser(input).subscribe({
      next: (created) => {
        this.form.controls.password.setValue('');
        void this.router.navigateByUrl('/admin/users', { state: { userCreated: true, createdEmail: created.email } });
      },
      error: (failure: unknown) => {
        this.saving.set(false);
        this.form.controls.password.setValue('');
        const code = publicErrorCode(failure);
        this.error.set(code === 'email_already_exists'
          ? 'Cet email est déjà utilisé.'
          : code === 'customer_number_already_exists'
            ? 'Ce numéro client est déjà utilisé.'
            : "Impossible de créer l'utilisateur.");
      },
    });
  }

  private focusFirstInvalid(): void {
    this.fields.toArray().map((field) => field.nativeElement)
      .find((field) => field.getAttribute('aria-invalid') === 'true')?.focus();
  }
}

function nullable(value: string): string | null {
  const trimmed = value.trim();
  return trimmed === '' ? null : trimmed;
}

function runeLength(value: string): number { return Array.from(value).length; }

function requiredTrimmedText(max: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => {
    const trimmed = control.value.trim();
    return trimmed === '' || runeLength(trimmed) > max ? { text: true } : null;
  };
}

function optionalTrimmedText(max: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => {
    const trimmed = control.value.trim();
    return trimmed !== '' && runeLength(trimmed) > max ? { text: true } : null;
  };
}

function addressText(max: number, required: () => boolean): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => {
    const trimmed = control.value.trim();
    if (trimmed === '') return required() ? { required: true } : null;
    return runeLength(trimmed) > max ? { maxlength: true } : null;
  };
}

function noOuterWhitespace(control: AbstractControl<string>): ValidationErrors | null {
  return control.value === control.value.trim() ? null : { outerWhitespace: true };
}

function passwordLength(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value;
  return runeLength(value) >= 10 && new TextEncoder().encode(value).length <= 1024 ? null : { passwordLength: true };
}

function publicErrorCode(value: unknown): string | null {
  if (typeof value !== 'object' || value === null) return null;
  const failure = value as Record<string, unknown>;
  const body = failure['error'];
  if (typeof body !== 'object' || body === null) return null;
  const envelope = body as Record<string, unknown>;
  const error = envelope['error'];
  if (typeof error !== 'object' || error === null) return null;
  const code = (error as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
