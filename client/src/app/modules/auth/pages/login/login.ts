import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { Router } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { finalize } from 'rxjs';

import { AuthApiService } from '../../../../core/auth/auth-api.service';
import { destinationForIdentity } from '../../../../core/auth/auth-destination';
import { SessionExpirationCoordinator } from '../../../../core/auth/session-expiration-coordinator';
import { SessionState } from '../../../../core/session/session-state';

interface PublicApiError {
  readonly error?: {
    readonly code?: unknown;
  };
}

@Component({
  selector: 'app-login',
  imports: [ReactiveFormsModule, MatButtonModule, MatFormFieldModule, MatInputModule, TranslocoPipe],
  templateUrl: './login.html',
  styleUrl: './login.scss',
})
/** Relie le formulaire à l'API, publie l'identité dans SessionState puis choisit la destination du rôle. */
export class LoginPage {
  private readonly authApi = inject(AuthApiService);
  private readonly session = inject(SessionState);
  private readonly sessionExpiration = inject(SessionExpirationCoordinator);
  private readonly router = inject(Router);

  readonly isSubmitting = signal(false);
  readonly loginError = signal<string | null>(null);
  readonly sessionExpirationMessage = signal(
    this.sessionExpiration.consumeMessage() === null ? null : 'auth.feedback.sessionExpired',
  );
  readonly loginForm = new FormGroup({
    email: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.email],
    }),
    password: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required],
    }),
  });

  submit(): void {
    if (this.isSubmitting()) {
      return;
    }

    this.loginError.set(null);
    this.sessionExpirationMessage.set(null);

    if (this.loginForm.invalid) {
      this.loginForm.markAllAsTouched();
      return;
    }

    this.isSubmitting.set(true);
    this.authApi
      .login(this.loginForm.getRawValue())
      .pipe(finalize(() => this.isSubmitting.set(false)))
      .subscribe({
        // La navigation intervient après la publication de l'identité pour que guards et layouts voient la session.
        next: (identity) => {
          this.session.setAuthenticated(identity);
          void this.router.navigateByUrl(destinationForIdentity(identity)).then(
            (navigated) => {
              if (!navigated) {
                this.loginError.set('auth.feedback.navigationUnavailable');
              }
            },
            () => this.loginError.set('auth.feedback.navigationUnavailable'),
          );
        },
        error: (error: unknown) => this.loginError.set(this.publicErrorMessage(error)),
      });
  }

  private publicErrorMessage(error: unknown): string {
    if (
      error instanceof HttpErrorResponse &&
      error.status === 401 &&
      this.errorCode(error) === 'invalid_credentials'
    ) {
      return 'auth.feedback.invalidCredentials';
    }

    if (error instanceof HttpErrorResponse && error.status >= 400 && error.status < 500) {
      return 'auth.feedback.invalidRequest';
    }

    return 'auth.feedback.unavailable';
  }

  private errorCode(error: HttpErrorResponse): unknown {
    return typeof error.error === 'object' && error.error !== null
      ? (error.error as PublicApiError).error?.code
      : undefined;
  }
}
