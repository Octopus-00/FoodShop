import { HttpErrorResponse } from '@angular/common/http';
import {
  Component,
  ElementRef,
  inject,
  OnInit,
  QueryList,
  signal,
  ViewChild,
  ViewChildren,
} from '@angular/core';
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
const CAPTCHA_LOAD_ERROR =
  'Le code de confirmation n’a pas pu être chargé. Utilisez « Nouveau code » pour réessayer.';
const CAPTCHA_INCORRECT_MESSAGE =
  'Le code de confirmation est incorrect. Un nouveau code a été généré.';
const CAPTCHA_EXPIRED_MESSAGE =
  "Le code de confirmation n'est plus valide. Un nouveau code a été généré.";
const CAPTCHA_UNAVAILABLE_MESSAGE =
  'Le code de confirmation est temporairement indisponible. Demandez un nouveau code.';
const CAPTCHA_ALPHABET = /^[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{6}$/i;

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

function captchaAnswer(control: AbstractControl<string>): ValidationErrors | null {
  const value = control.value.trim();
  if (value === '') return { required: true };
  return CAPTCHA_ALPHABET.test(value) ? null : { captcha: true };
}

@Component({
  selector: 'app-contact',
  imports: [ReactiveFormsModule],
  templateUrl: './contact.html',
  styleUrl: './contact.scss',
})
/** Valide et normalise le formulaire public avant de déléguer l'envoi et l'anti-abus au backend. */
export class ContactPage implements OnInit {
  private readonly api = inject(ContactApiService);
  @ViewChildren('field', { read: ElementRef }) private fields?: QueryList<ElementRef<HTMLElement>>;
  @ViewChildren('feedback', { read: ElementRef }) private feedback?: QueryList<ElementRef<HTMLElement>>;
  @ViewChild('captchaField', { read: ElementRef })
  private captchaField?: ElementRef<HTMLInputElement>;

  readonly submitting = signal(false);
  readonly success = signal('');
  readonly error = signal('');
  readonly captchaLoading = signal(false);
  readonly captchaId = signal('');
  readonly captchaImageSrc = signal('');
  readonly captchaExpiresInSeconds = signal(0);
  readonly captchaLoadError = signal('');
  readonly captchaInteracted = signal(false);
  readonly captchaSubmitAttempted = signal(false);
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
    captchaAnswer: new FormControl('', {
      nonNullable: true,
      validators: [captchaAnswer],
    }),
    privacyAccepted: new FormControl(false, {
      nonNullable: true,
      validators: [Validators.requiredTrue],
    }),
  });

  ngOnInit(): void {
    this.loadCaptcha();
  }

  loadCaptcha(focusOnSuccess = false, discardCurrent = false): void {
    if (this.captchaLoading()) return;
    this.resetCaptchaAnswer();
    this.captchaLoadError.set('');
    if (discardCurrent) this.clearCaptcha();
    this.captchaLoading.set(true);
    this.api
      .loadCaptcha()
      .pipe(finalize(() => this.captchaLoading.set(false)))
      .subscribe({
        next: (captcha) => {
          this.captchaId.set(captcha.id);
          this.captchaImageSrc.set(captcha.imageSrc);
          this.captchaExpiresInSeconds.set(captcha.expiresInSeconds);
          this.resetCaptchaAnswer();
          if (focusOnSuccess) {
            setTimeout(() => {
              this.resetCaptchaAnswer();
              this.captchaField?.nativeElement.focus();
            });
          }
        },
        error: () => {
          this.captchaLoadError.set(CAPTCHA_LOAD_ERROR);
        },
      });
  }

  submit(): void {
    if (this.submitting() || this.captchaLoading()) return;
    this.success.set('');
    this.error.set('');
    this.captchaSubmitAttempted.set(true);
    if (this.form.invalid || !this.captchaId()) {
      this.form.markAllAsTouched();
      if (!this.captchaId()) this.captchaLoadError.set(CAPTCHA_LOAD_ERROR);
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
        captcha_id: this.captchaId(),
        captcha_answer: value.captchaAnswer.trim().toUpperCase(),
      })
      .pipe(finalize(() => this.submitting.set(false)))
      .subscribe({
        next: (response) => {
          this.form.reset();
          this.clearCaptcha();
          this.success.set(response.message || 'Votre message a bien été envoyé.');
          this.focusFeedback();
          this.loadCaptcha();
        },
        error: (failure: unknown) => {
          const code = this.errorCode(failure);
          if (failure instanceof HttpErrorResponse && failure.status === 400 && code === 'captcha_incorrect') {
            this.error.set(CAPTCHA_INCORRECT_MESSAGE);
            this.loadCaptcha(true, true);
            return;
          } else if (
            failure instanceof HttpErrorResponse &&
            failure.status === 410 &&
            code === 'captcha_expired'
          ) {
            this.error.set(CAPTCHA_EXPIRED_MESSAGE);
            this.loadCaptcha(true, true);
            return;
          } else if (failure instanceof HttpErrorResponse && failure.status === 429) {
            this.error.set(RATE_LIMIT_MESSAGE);
          } else if (
            failure instanceof HttpErrorResponse &&
            failure.status === 503 &&
            code === 'captcha_unavailable'
          ) {
            this.error.set(CAPTCHA_UNAVAILABLE_MESSAGE);
            this.resetCaptchaAnswer();
            this.clearCaptcha();
          } else if (
            failure instanceof HttpErrorResponse &&
            failure.status === 503 &&
            code === 'mail_delivery_failed'
          ) {
            this.error.set(UNAVAILABLE_MESSAGE);
            this.loadCaptcha(false, true);
          } else {
            this.error.set(GENERIC_ERROR_MESSAGE);
            this.loadCaptcha(false, true);
          }
          this.focusFeedback();
        },
      });
  }

  invalid(control: AbstractControl): boolean {
    return control.invalid && control.touched;
  }

  captchaInvalid(): boolean {
    return (
      this.form.controls.captchaAnswer.invalid &&
      (this.captchaInteracted() || this.captchaSubmitAttempted())
    );
  }

  captchaBlurred(): void {
    this.captchaInteracted.set(true);
  }

  private focusFirstInvalid(): void {
    this.fields
      ?.find((field) => field.nativeElement.getAttribute('aria-invalid') === 'true')
      ?.nativeElement.focus();
  }

  private focusFeedback(): void {
    setTimeout(() => this.feedback?.first?.nativeElement.focus());
  }

  private clearCaptcha(): void {
    this.captchaId.set('');
    this.captchaImageSrc.set('');
    this.captchaExpiresInSeconds.set(0);
  }

  private resetCaptchaAnswer(): void {
    const control = this.form.controls.captchaAnswer;
    this.captchaInteracted.set(false);
    this.captchaSubmitAttempted.set(false);
    control.reset('', { emitEvent: false });
    control.markAsPristine({ onlySelf: true });
    control.markAsUntouched({ onlySelf: true });
    control.updateValueAndValidity({ onlySelf: true, emitEvent: false });
  }

  private errorCode(failure: unknown): string {
    if (!(failure instanceof HttpErrorResponse)) return '';
    const envelope = failure.error as { error?: { code?: unknown } } | null;
    return typeof envelope?.error?.code === 'string' ? envelope.error.code : '';
  }
}
