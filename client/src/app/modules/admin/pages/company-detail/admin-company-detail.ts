import { Component, ElementRef, inject, OnInit, signal, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors, ValidatorFn, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AdminCompaniesApiService } from '../../data-access/admin-companies-api.service';
import { AdminCompanyDetail, AdminUpdateCompanyRequest } from '../../data-access/admin-companies-api.models';

@Component({
  selector: 'app-admin-company-detail',
  imports: [ReactiveFormsModule, MatButtonModule, MatInputModule, RouterLink],
  templateUrl: './admin-company-detail.html',
  styleUrl: './admin-company-detail.scss',
})
export class AdminCompanyDetailPage implements OnInit {
  private readonly api = inject(AdminCompaniesApiService);
  private readonly route = inject(ActivatedRoute);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };

  readonly loading = signal(true);
  readonly loadError = signal('');
  readonly saving = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly company = signal<AdminCompanyDetail | null>(null);
  readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(255) }),
    email: new FormControl('', { nonNullable: true, validators: optionalEmail }),
    phone: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50) }),
    address: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(255) }),
    postalCode: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(20) }),
    locality: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
    country: new FormControl('', { nonNullable: true, validators: requiredTrimmedText(100) }),
  });

  ngOnInit(): void { this.load(); }

  load(statusMessage = ''): void {
    this.loading.set(true);
    this.loadError.set('');
    this.api.getCompany(this.route.snapshot.paramMap.get('id') ?? '').subscribe({
      next: (company) => {
        this.company.set(company);
        this.resetForm(company);
        this.loading.set(false);
        if (statusMessage) this.message.set(statusMessage);
      },
      error: (failure: unknown) => {
        this.loading.set(false);
        this.loadError.set(httpStatus(failure) === 404 ? 'Société introuvable.' : 'Impossible de charger la société.');
      },
    });
  }

  submit(): void {
    const company = this.company();
    if (!company || this.saving()) return;
    this.error.set('');
    this.message.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }
    const value = this.form.getRawValue();
    const input: AdminUpdateCompanyRequest = {
      name: value.name.trim(), email: nullable(value.email), phone: nullable(value.phone),
      address: value.address.trim(), postal_code: value.postalCode.trim(), locality: value.locality.trim(),
      country: value.country.trim(), expected_updated_at: company.updatedAt,
    };
    this.saving.set(true);
    this.api.updateCompany(company.id, input).subscribe({
      next: (updated) => {
        this.company.set(updated);
        this.resetForm(updated);
        this.saving.set(false);
        this.message.set('Société mise à jour.');
      },
      error: (failure: unknown) => {
        this.saving.set(false);
        if (publicErrorCode(failure) === 'stale_company') {
          this.load('La société a été modifiée entre-temps. Les données ont été rechargées.');
          return;
        }
        this.error.set('Impossible de mettre à jour la société.');
      },
    });
  }

  private resetForm(company: AdminCompanyDetail): void {
    this.form.reset({ name: company.name, email: company.email ?? '', phone: company.phone ?? '', address: company.address, postalCode: company.postalCode, locality: company.locality, country: company.country });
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
function optionalTrimmedText(maximum: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => { const value = control.value.trim(); return value !== '' && runeLength(value) > maximum ? { text: true } : null; };
}
function optionalEmail(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value, trimmed = value.trim();
  if (trimmed === '') return null;
  if (value !== trimmed || runeLength(trimmed) > 255) return { email: true };
  return Validators.email(control);
}
function httpStatus(value: unknown): number | null {
  return typeof value === 'object' && value !== null && typeof (value as Record<string, unknown>)['status'] === 'number' ? (value as Record<string, number>)['status'] : null;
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
