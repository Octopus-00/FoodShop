import { CdkTrapFocus } from '@angular/cdk/a11y';
import { Component, ElementRef, inject, OnInit, signal, ViewChild, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors, ValidatorFn, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatInputModule } from '@angular/material/input';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AdminUsersApiService } from '../../data-access/admin-users-api.service';
import { AdminUpdateUserRequest, AdminUserDetail } from '../../data-access/admin-users-api.models';

@Component({
  selector: 'app-admin-user-detail',
  imports: [CdkTrapFocus, ReactiveFormsModule, MatButtonModule, MatInputModule, RouterLink],
  templateUrl: './admin-user-detail.html',
  styleUrl: './admin-user-detail.scss',
})
/** Charge le compte désigné par la route puis orchestre édition, statut et lien de mot de passe. */
export class AdminUserDetailPage implements OnInit {
  private readonly api = inject(AdminUsersApiService);
  private readonly route = inject(ActivatedRoute);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };
  @ViewChild('deactivateTrigger', { read: ElementRef }) private deactivateTrigger?: ElementRef<HTMLButtonElement>;

  readonly loading = signal(true);
  readonly loadError = signal('');
  readonly saving = signal(false);
  readonly changingActive = signal(false);
  readonly sendingPasswordLink = signal(false);
  readonly confirmingDeactivation = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly user = signal<AdminUserDetail | null>(null);
  readonly form = new FormGroup({
    customerNumber: new FormControl('', { nonNullable: true, validators: optionalTrimmedText(50) }),
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email, Validators.maxLength(255), noOuterWhitespace] }),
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
  }

  ngOnInit(): void { this.load(); }

  addressRequired(): boolean {
    const user = this.user();
    return user?.role === 'USER' && user.customerType === 'INDIVIDUAL';
  }

  // Un rechargement repart du modèle serveur afin que le formulaire reflète la dernière version persistée.
  load(statusMessage = ''): void {
    this.loading.set(true);
    this.loadError.set('');
    this.api.getUser(this.route.snapshot.paramMap.get('id') ?? '').subscribe({
      next: (user) => {
        this.user.set(user);
        this.resetForm(user);
        this.loading.set(false);
        if (statusMessage) this.message.set(statusMessage);
      },
      error: (failure: unknown) => {
        this.loading.set(false);
        this.loadError.set(httpStatus(failure) === 404 ? 'Utilisateur introuvable.' : "Impossible de charger l'utilisateur.");
      },
    });
  }

  // L'horodatage attendu accompagne l'édition pour détecter une mise à jour concurrente côté backend.
  submit(): void {
    const user = this.user();
    if (!user || this.saving()) return;
    this.error.set('');
    this.message.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }
    const value = this.form.getRawValue();
    const input: AdminUpdateUserRequest = {
      customer_number: nullable(value.customerNumber),
      email: value.email,
      first_name: value.firstName.trim(),
      last_name: value.lastName.trim(),
      phone: nullable(value.phone),
      address: nullable(value.address),
      postal_code: nullable(value.postalCode),
      locality: nullable(value.locality),
      country: nullable(value.country),
      expected_updated_at: user.updatedAt,
    };
    this.saving.set(true);
    this.api.updateUser(user.id, input).subscribe({
      next: (updated) => {
        this.user.set(updated);
        this.resetForm(updated);
        this.saving.set(false);
        this.message.set('Utilisateur mis à jour.');
      },
      error: (failure: unknown) => {
        this.saving.set(false);
        const code = publicErrorCode(failure);
        if (code === 'stale_user') {
          this.load("L'utilisateur a été modifié entre-temps. Les données ont été rechargées.");
          return;
        }
        this.error.set(code === 'email_already_exists'
          ? 'Cet email est déjà utilisé.'
          : code === 'customer_number_already_exists'
            ? 'Ce numéro client est déjà utilisé.'
            : "Impossible de mettre à jour l'utilisateur.");
      },
    });
  }

  requestDeactivation(): void {
    if (!this.user()?.active || this.changingActive()) return;
    this.error.set('');
    this.message.set('');
    this.confirmingDeactivation.set(true);
  }

  cancelDeactivation(): void {
    const trigger = this.deactivateTrigger?.nativeElement;
    this.confirmingDeactivation.set(false);
    setTimeout(() => trigger?.focus());
  }

  deactivate(): void {
    if (!this.confirmingDeactivation()) return;
    this.changeActive(false);
  }

  activate(): void { this.changeActive(true); }

  roleLabel(): string {
    return { USER: 'Client', EMPLOYEE: 'Employé', ADMIN: 'Administrateur' }[this.user()?.role ?? 'USER'];
  }

  typeLabel(): string { return this.user()?.customerType === 'COMPANY' ? 'Entreprise' : 'Particulier'; }

  sendPasswordLink(): void {
    const user = this.user();
    if (!user || !user.active || (user.role === 'ADMIN' && user.passwordSet) || this.sendingPasswordLink()) return;
    this.error.set('');
    this.message.set('');
    this.sendingPasswordLink.set(true);
    const request = user.passwordSet
      ? this.api.sendPasswordReset(user.id)
      : this.api.resendPasswordInvitation(user.id);
    request.subscribe({
      next: () => {
        this.sendingPasswordLink.set(false);
        const message = user.passwordSet ? 'Lien de réinitialisation envoyé.' : 'Invitation envoyée.';
        if (user.passwordSet) this.message.set(message);
        else this.load(message);
      },
      error: (failure: unknown) => {
        this.sendingPasswordLink.set(false);
        const code = publicErrorCode(failure);
        this.error.set(code === 'mail_delivery_failed'
          ? "Invitation créée mais l'email n'a pas pu être envoyé."
          : code === 'invalid_credential_state'
            ? "L'état du compte ne permet pas cette action. Rechargez la page."
            : "Impossible d'envoyer le lien sécurisé.");
      },
    });
  }

  private resetForm(user: AdminUserDetail): void {
    this.form.reset({
      customerNumber: user.customerNumber ?? '', email: user.email, firstName: user.firstName,
      lastName: user.lastName, phone: user.phone ?? '', address: user.address ?? '',
      postalCode: user.postalCode ?? '', locality: user.locality ?? '', country: user.country ?? '',
    });
    for (const control of Object.values(this.form.controls)) control.updateValueAndValidity({ emitEvent: false });
  }

  private changeActive(active: boolean): void {
    const user = this.user();
    if (!user || this.changingActive() || user.active === active) return;
    this.changingActive.set(true);
    this.confirmingDeactivation.set(false);
    this.error.set('');
    this.message.set('');
    const request = active
      ? this.api.activateUser(user.id, user.updatedAt)
      : this.api.deactivateUser(user.id, user.updatedAt);
    request.subscribe({
      next: () => {
        this.changingActive.set(false);
        this.load(active ? 'Utilisateur réactivé.' : 'Utilisateur désactivé.');
      },
      error: (failure: unknown) => {
        this.changingActive.set(false);
        const code = publicErrorCode(failure);
        if (code === 'stale_user') {
          this.load("L'utilisateur a été modifié entre-temps. Les données ont été rechargées.");
          return;
        }
        this.error.set({
          already_active: "L'utilisateur est déjà actif.",
          already_inactive: "L'utilisateur est déjà inactif.",
          cannot_deactivate_self: 'Vous ne pouvez pas désactiver votre propre compte.',
          last_active_admin: 'Le dernier administrateur actif ne peut pas être désactivé.',
          not_found: 'Utilisateur introuvable.',
        }[code ?? ''] ?? "Impossible de modifier l'état de l'utilisateur.");
      },
    });
  }

  private focusFirstInvalid(): void {
    this.fields.toArray().map((field) => field.nativeElement)
      .find((field) => field.getAttribute('aria-invalid') === 'true')?.focus();
  }
}

function nullable(value: string): string | null { const trimmed = value.trim(); return trimmed === '' ? null : trimmed; }
function runeLength(value: string): number { return Array.from(value).length; }
function requiredTrimmedText(max: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => {
    const trimmed = control.value.trim(); return trimmed === '' || runeLength(trimmed) > max ? { text: true } : null;
  };
}
function optionalTrimmedText(max: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null => {
    const trimmed = control.value.trim(); return trimmed !== '' && runeLength(trimmed) > max ? { text: true } : null;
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
function httpStatus(value: unknown): number | null {
  return typeof value === 'object' && value !== null && typeof (value as Record<string, unknown>)['status'] === 'number'
    ? (value as Record<string, number>)['status'] : null;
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
