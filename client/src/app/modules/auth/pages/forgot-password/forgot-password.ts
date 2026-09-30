import { HttpErrorResponse } from '@angular/common/http';
import { Component, ElementRef, inject, signal, ViewChild } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { finalize } from 'rxjs';
import { AuthApiService } from '../../../../core/auth/auth-api.service';

// Le même message couvre compte absent, demande acceptée et limitation pour éviter l'énumération d'adresses.
const OPAQUE_MESSAGE = 'auth.forgotPassword.success';

@Component({
  selector: 'app-forgot-password',
  imports: [ReactiveFormsModule, MatButtonModule, MatFormFieldModule, MatInputModule, RouterLink, TranslocoPipe],
  templateUrl: './forgot-password.html',
  styleUrl: '../password-flow.scss',
})
/** Orchestre le formulaire public sans déduire côté client si le compte existe. */
export class ForgotPasswordPage {
  private readonly api = inject(AuthApiService);
  @ViewChild('emailInput') private emailInput?: ElementRef<HTMLInputElement>;
  @ViewChild('feedback') private feedback?: ElementRef<HTMLElement>;

  readonly submitting = signal(false);
  readonly message = signal('');
  readonly error = signal('');
  readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.email] }),
  });

  submit(): void {
    if (this.submitting()) return;
    this.message.set('');
    this.error.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.emailInput?.nativeElement.focus());
      return;
    }
    this.submitting.set(true);
    this.api.forgotPassword({ email: this.form.controls.email.value })
      .pipe(finalize(() => this.submitting.set(false)))
      .subscribe({
        next: () => this.showMessage(),
        error: (failure: unknown) => {
          if (failure instanceof HttpErrorResponse && failure.status === 429) {
            this.showMessage();
            return;
          }
          this.error.set('auth.forgotPassword.error');
          this.focusFeedback();
        },
      });
  }

  private showMessage(): void {
    this.message.set(OPAQUE_MESSAGE);
    this.focusFeedback();
  }

  private focusFeedback(): void {
    setTimeout(() => this.feedback?.nativeElement.focus());
  }
}
