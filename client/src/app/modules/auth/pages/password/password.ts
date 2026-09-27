import { HttpErrorResponse } from '@angular/common/http';
import { Component, ElementRef, inject, signal, ViewChild, ViewChildren } from '@angular/core';
import { AbstractControl, FormControl, FormGroup, ReactiveFormsModule, ValidationErrors } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { finalize } from 'rxjs';
import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { passwordPolicyValidator } from '../../../../core/auth/password-policy';
import { PasswordTokenFragmentService } from '../../../../core/auth/password-token-fragment.service';

type PasswordMode = 'set' | 'reset';

@Component({
  selector: 'app-password',
  imports: [ReactiveFormsModule, MatButtonModule, MatFormFieldModule, MatInputModule, RouterLink],
  templateUrl: './password.html',
  styleUrl: '../password-flow.scss',
})
export class PasswordPage {
  private readonly api = inject(AuthApiService);
  private readonly mode: PasswordMode = inject(ActivatedRoute).snapshot.data['mode'] as PasswordMode;
  // Le token opaque est consommé depuis le fragment puis retiré de l'URL par le service dédié.
  private token: string | null = inject(PasswordTokenFragmentService).consume();
  @ViewChildren('passwordField') private passwordFields!: { toArray(): ElementRef<HTMLInputElement>[] };
  @ViewChild('feedback') private feedback?: ElementRef<HTMLElement>;

  readonly submitting = signal(false);
  readonly success = signal(false);
  readonly hasToken = signal(this.token !== null);
  readonly error = signal(this.token === null ? 'Ce lien est invalide ou a expiré.' : '');
  readonly form = new FormGroup({
    password: new FormControl('', { nonNullable: true, validators: [passwordPolicyValidator()] }),
    confirmation: new FormControl('', { nonNullable: true }),
  }, { validators: passwordsMatch });

  title(): string {
    return this.mode === 'set' ? 'Définir votre mot de passe' : 'Réinitialiser votre mot de passe';
  }

  // Set et reset partagent le formulaire, mais sélectionnent l'endpoint selon la donnée de route.
  submit(): void {
    if (this.submitting() || this.success() || this.token === null) return;
    this.error.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }
    const request = { token: this.token, password: this.form.controls.password.value };
    this.submitting.set(true);
    const response = this.mode === 'set' ? this.api.setPassword(request) : this.api.resetPassword(request);
    response.pipe(finalize(() => this.submitting.set(false))).subscribe({
      next: () => {
        // Une réussite rend le token inutilisable dans cette instance et efface les mots de passe saisis.
        this.token = null;
        this.hasToken.set(false);
        this.form.reset();
        this.success.set(true);
        this.focusFeedback();
      },
      error: (failure: unknown) => {
        const code = publicErrorCode(failure);
        if (code === 'invalid_or_expired_token') {
          this.token = null;
          this.hasToken.set(false);
          this.error.set('Ce lien est invalide ou a expiré.');
        } else if (code === 'invalid_password') {
          this.error.set('Le mot de passe doit contenir au moins 8 caractères.');
        } else {
          this.error.set('Le service est momentanément indisponible. Réessayez.');
        }
        this.focusFeedback();
      },
    });
  }

  successMessage(): string {
    return this.mode === 'set'
      ? 'Votre mot de passe a été défini.'
      : 'Votre mot de passe a été réinitialisé.';
  }

  private focusFirstInvalid(): void {
    this.passwordFields.toArray().map((field) => field.nativeElement)
      .find((field) => field.getAttribute('aria-invalid') === 'true')?.focus();
  }

  private focusFeedback(): void {
    setTimeout(() => this.feedback?.nativeElement.focus());
  }
}

function passwordsMatch(control: AbstractControl): ValidationErrors | null {
  const password = control.get('password')?.value;
  const confirmation = control.get('confirmation')?.value;
  return password === confirmation ? null : { passwordMismatch: true };
}

function publicErrorCode(value: unknown): string | null {
  if (!(value instanceof HttpErrorResponse) || typeof value.error !== 'object' || value.error === null) return null;
  const error = (value.error as Record<string, unknown>)['error'];
  if (typeof error !== 'object' || error === null) return null;
  const code = (error as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
