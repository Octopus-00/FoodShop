import { Component, ElementRef, inject, signal, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors, ValidatorFn, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { Router, RouterLink } from '@angular/router';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCreateCompanyRequest } from '../../data-access/admin-companies-api.models';

@Component({ selector: 'app-admin-company-create', imports: [ReactiveFormsModule, MatButtonModule, RouterLink], templateUrl: './admin-company-create.html', styleUrl: './admin-company-create.scss' })
export class AdminCompanyCreatePage {
  private readonly api = inject(AdminCompaniesApiService);
  private readonly router = inject(Router);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };
  readonly saving = signal(false);
  readonly error = signal('');
  readonly form = new FormGroup({
    customerNumber: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50, false) }),
    firstName: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    lastName: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    loginEmail: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255), noOuterWhitespace] }),
    accountPhone: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50, false) }),
    password: new FormControl('', { nonNullable: true, validators: passwordLength }),
    name: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(255) }),
    companyEmail: new FormControl('', { nonNullable: true, validators: optionalEmail }),
    companyPhone: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50, false) }),
    address: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(255) }),
    postalCode: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(20) }),
    locality: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    country: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
  });

  submit(): void {
    if (this.saving()) return;
    this.error.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }
    const value = this.form.getRawValue();
    const request: AdminCreateCompanyRequest = {
      main_account: { customer_number: nullable(value.customerNumber), email: value.loginEmail, password: value.password, first_name: value.firstName.trim(), last_name: value.lastName.trim(), phone: nullable(value.accountPhone) },
      company: { name: value.name.trim(), email: nullable(value.companyEmail), phone: nullable(value.companyPhone), address: value.address.trim(), postal_code: value.postalCode.trim(), locality: value.locality.trim(), country: value.country.trim() },
    };
    this.saving.set(true);
    this.api.createCompany(request).subscribe({
      next: (created) => {
        this.form.controls.password.setValue('');
        void this.router.navigateByUrl('/admin/companies', { state: { companyCreated: true, createdName: created.name } });
      },
      error: (failure: unknown) => {
        this.saving.set(false);
        this.form.controls.password.setValue('');
        const code = publicErrorCode(failure);
        this.error.set(code === 'email_already_exists' ? 'Cet email de connexion est déjà utilisé.' : code === 'customer_number_already_exists' ? 'Ce numéro client est déjà utilisé.' : 'Impossible de créer la société.');
      },
    });
  }

  private focusFirstInvalid(): void {
    this.fields.toArray().map((field) => field.nativeElement).find((field) => field.getAttribute('aria-invalid') === 'true')?.focus();
  }
}

function nullable(value: string): string | null { const trimmed = value.trim(); return trimmed === '' ? null : trimmed; }
function runeLength(value: string): number { return Array.from(value).length; }
function requiredTrimmedText(maximum: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => { const value = control.value.trim(); return value === '' || runeLength(value) > maximum ? { text: true } : null; };
}
function optionalTrimmedText(maximum: number, rejectOuterWhitespace: boolean): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => { const value = control.value, trimmed = value.trim(); return (rejectOuterWhitespace && trimmed !== '' && value !== trimmed) || runeLength(trimmed) > maximum ? { text: true } : null; };
}
function noOuterWhitespace(control: AbstractControl<string>): ValidationErrors | null { return control.value === control.value.trim() ? null : { outerWhitespace: true }; }
function optionalEmail(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value, trimmed = value.trim();
  if (trimmed === '') return null;
  if (value !== trimmed || runeLength(trimmed) > 255) return { email: true };
  return Validators.email(control);
}
function passwordLength(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value;
  return runeLength(value) >= 10 && new TextEncoder().encode(value).length <= 1024 ? null : { passwordLength: true };
}
function publicErrorCode(value: unknown): string | null {
  if (typeof value !== 'object' || value === null) return null;
  const body = (value as Record<string, unknown>)['error'];
  if (typeof body !== 'object' || body === null) return null;
  const error = (body as Record<string, unknown>)['error'];
  if (typeof error !== 'object' || error === null) return null;
  const code = (error as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
