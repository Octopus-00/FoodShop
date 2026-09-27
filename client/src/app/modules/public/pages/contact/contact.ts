import { HttpErrorResponse } from '@angular/common/http';
import { Component, ElementRef, inject, QueryList, signal, ViewChildren } from '@angular/core';
import {
  AbstractControl,
  FormControl,
  FormGroup,
  ReactiveFormsModule,
  ValidationErrors,
  ValidatorFn,
  Validators,
} from '@angular/forms';
import { finalize } from 'rxjs';

import { ContactApiService } from '../../data-access/contact-api.service';

const RATE_LIMIT_MESSAGE = 'Trop de messages ont été envoyés. Veuillez réessayer plus tard.';
const UNAVAILABLE_MESSAGE =
  'Le message n’a pas pu être envoyé pour le moment. Veuillez réessayer plus tard.';
const GENERIC_ERROR_MESSAGE = 'Une erreur est survenue lors de l’envoi du message.';

// Array.from compte les points de code affichés plutôt que les unités UTF-16 de String.length.
function unicodeMaxLength(limit: number): ValidatorFn {
  return (control: AbstractControl<string>): ValidationErrors | null =>
    Array.from(control.value).length > limit ? { maxlength: { requiredLength: limit } } : null;
}

function trimmedRequired(control: AbstractControl<string>): ValidationErrors | null {
  return control.value.trim() === '' ? { required: true } : null;
}

function trimmedEmail(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value.trim();
  return value !== '' && Validators.email(new FormControl(value)) ? { email: true } : null;
}

@Component({
  selector: 'app-contact',
  imports: [ReactiveFormsModule],
  templateUrl: './contact.html',
  styleUrl: './contact.scss',
})
/** Valide et normalise le formulaire public avant de déléguer l'envoi et l'anti-abus au backend. */
export class ContactPage {
  private readonly api = inject(ContactApiService);
  @ViewChildren('field', { read: ElementRef }) private fields?: QueryList<ElementRef<HTMLElement>>;
  @ViewChildren('feedback', { read: ElementRef }) private feedback?: QueryList<ElementRef<HTMLElement>>;

  readonly submitting = signal(false);
  readonly success = signal('');
  readonly error = signal('');
  readonly form = new FormGroup({
    company: new FormControl('', { nonNullable: true, validators: [unicodeMaxLength(255)] }),
    lastName: new FormControl('', {
      nonNullable: true,
      validators: [trimmedRequired, unicodeMaxLength(100)],
    }),
    firstName: new FormControl('', {
      nonNullable: true,
      validators: [trimmedRequired, unicodeMaxLength(100)],
    }),
    address: new FormControl('', {
      nonNullable: true,
      validators: [trimmedRequired, unicodeMaxLength(255)],
    }),
    postalLocality: new FormControl('', {
      nonNullable: true,
      validators: [trimmedRequired, unicodeMaxLength(150)],
    }),
    phone: new FormControl('', { nonNullable: true, validators: [unicodeMaxLength(50)] }),
    email: new FormControl('', {
      nonNullable: true,
      validators: [trimmedRequired, unicodeMaxLength(254), trimmedEmail],
    }),
    message: new FormControl('', {
      nonNullable: true,
      validators: [trimmedRequired, unicodeMaxLength(2000)],
    }),
    privacyAccepted: new FormControl(false, {
      nonNullable: true,
      validators: [Validators.requiredTrue],
    }),
  });

  submit(): void {
    if (this.submitting()) return;
    this.success.set('');
    this.error.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      setTimeout(() => this.focusFirstInvalid());
      return;
    }

    // Les champs structurés sont nettoyés ; le message conserve volontairement sa mise en forme saisie.
    const value = this.form.getRawValue();
    this.submitting.set(true);
    this.api
      .sendContact({
        company: value.company.trim(),
        last_name: value.lastName.trim(),
        first_name: value.firstName.trim(),
        address: value.address.trim(),
        postal_locality: value.postalLocality.trim(),
        phone: value.phone.trim(),
        email: value.email.trim(),
        message: value.message,
        privacy_accepted: true,
      })
      .pipe(finalize(() => this.submitting.set(false)))
      .subscribe({
        next: (response) => {
          this.form.reset();
          this.success.set(response.message || 'Votre message a bien été envoyé.');
          this.focusFeedback();
        },
        error: (failure: unknown) => {
          if (failure instanceof HttpErrorResponse && failure.status === 429) {
            this.error.set(RATE_LIMIT_MESSAGE);
          } else if (failure instanceof HttpErrorResponse && failure.status === 503) {
            this.error.set(UNAVAILABLE_MESSAGE);
          } else {
            this.error.set(GENERIC_ERROR_MESSAGE);
          }
          this.focusFeedback();
        },
      });
  }

  invalid(control: AbstractControl): boolean {
    return control.invalid && control.touched;
  }

  private focusFirstInvalid(): void {
    this.fields
      ?.find((field) => field.nativeElement.getAttribute('aria-invalid') === 'true')
      ?.nativeElement.focus();
  }

  private focusFeedback(): void {
    setTimeout(() => this.feedback?.first?.nativeElement.focus());
  }
}
