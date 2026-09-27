import { Component, ElementRef, inject, OnInit, signal, ViewChild, ViewChildren } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { switchMap } from 'rxjs';
import { AdminSellerSettingsApiService } from '../../data-access/admin-seller-settings-api.service';
import { SellerSettings } from '../../data-access/admin-seller-settings-api.models';

const maxImageBytes = 5 * 1024 * 1024;

@Component({
  selector: 'app-admin-seller-settings',
  imports: [ReactiveFormsModule, MatButtonModule],
  templateUrl: './admin-seller-settings.html',
  styleUrl: './admin-seller-settings.scss',
})
/** Édite l'identité globale du vendeur et son logo, indépendamment des réglages propres à une Company. */
export class AdminSellerSettingsPage implements OnInit {
  private readonly api = inject(AdminSellerSettingsApiService);
  @ViewChildren('field') private fields!: { toArray(): ElementRef<HTMLElement>[] };
  @ViewChild('fileInput') private fileInput?: ElementRef<HTMLInputElement>;
  private loadGeneration = 0;

  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly logoBusy = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly logoError = signal('');
  readonly logoMessage = signal('');
  readonly selectedLogo = signal<File | null>(null);
  readonly settings = signal<SellerSettings | null>(null);
  readonly reloadNeeded = signal(false);

  readonly form = new FormGroup({
    legalName: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.maxLength(255)] }),
    address: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.maxLength(255)] }),
    postalCode: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.maxLength(20)] }),
    locality: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.maxLength(100)] }),
    country: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.maxLength(100)] }),
    uid: new FormControl('', { nonNullable:true, validators:Validators.maxLength(50) }),
    vatNumber: new FormControl('', { nonNullable:true, validators:Validators.maxLength(50) }),
    email: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.email,Validators.maxLength(255)] }),
    phone: new FormControl('', { nonNullable:true, validators:[Validators.required,Validators.maxLength(50)] }),
  });

  ngOnInit(): void { this.load(); }

  // Après un conflit, preserveDraft conserve la saisie pendant que la version serveur est rechargée.
  load(preserveDraft = false): void {
    const generation = ++this.loadGeneration;
    const before = this.form.getRawValue();
    const wasDirty = this.form.dirty;
    this.loading.set(true);
    this.api.get().subscribe({
      next: (settings) => {
        if (generation !== this.loadGeneration) return;
        this.apply(settings, preserveDraft || wasDirty || !sameValues(before, this.form.getRawValue()));
        this.reloadNeeded.set(false);
        this.loading.set(false);
        if (!preserveDraft) this.error.set('');
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.loading.set(false);
        this.error.set('Impossible de charger les paramètres. Réessayez.');
      },
    });
  }

  // expectedUpdatedAt protège la sauvegarde contre l'écrasement silencieux d'une édition concurrente.
  submit(): void {
    const current = this.settings();
    if (!current || this.saving() || this.logoBusy() || this.loading() || this.reloadNeeded()) return;
    this.message.set(''); this.error.set('');
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      queueMicrotask(() => this.fields.toArray().find((field) => this.form.get(field.nativeElement.getAttribute('formControlName') ?? '')?.invalid)?.nativeElement.focus());
      return;
    }
    const value = this.form.getRawValue();
    this.saving.set(true);
    this.api.update({
      legal_name:value.legalName,address:value.address,postal_code:value.postalCode,locality:value.locality,
      country:value.country,uid:nullable(value.uid),vat_number:nullable(value.vatNumber),email:value.email,
      phone:value.phone,expected_updated_at:current.updatedAt,
    }).subscribe({
      next: (settings) => { this.apply(settings); this.saving.set(false); this.message.set('Paramètres enregistrés.'); },
      error: (failure) => {
        this.saving.set(false);
        if (failure.error?.error?.code === 'stale_seller_settings') {
          this.error.set('Ces paramètres ont été modifiés entre-temps. Vérifiez vos saisies avant de les enregistrer à nouveau.');
          this.reloadNeeded.set(true);
          this.load(true);
        } else this.error.set('Impossible d’enregistrer les paramètres.');
      },
    });
  }

  selectLogo(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.item(0) ?? null;
    this.logoError.set(''); this.logoMessage.set(''); this.selectedLogo.set(null);
    if (!file) return;
    if (!['image/png','image/jpeg'].includes(file.type)) { this.logoError.set('Format d’image non pris en charge.'); input.value=''; return; }
    if (file.size > maxImageBytes) { this.logoError.set('Image trop volumineuse.'); input.value=''; return; }
    this.selectedLogo.set(file);
  }

  uploadLogo(): void {
    const file = this.selectedLogo();
    if (!file || this.logoBusy() || this.saving()) return;
    this.logoBusy.set(true); this.logoError.set(''); this.logoMessage.set('');
    this.api.uploadLogo(file).subscribe({
      next: (settings) => { this.apply(settings, this.form.dirty); this.selectedLogo.set(null); if(this.fileInput)this.fileInput.nativeElement.value=''; this.logoBusy.set(false); this.logoMessage.set('Logo mis à jour.'); },
      error: (failure) => { this.logoBusy.set(false); this.logoError.set(failure.status===413?'Image trop volumineuse.':failure.status===400||failure.status===422?'Format d’image non pris en charge.':'Impossible de mettre à jour le logo.'); },
    });
  }

  deleteLogo(): void {
    if (!this.settings()?.hasLogo || this.logoBusy() || this.saving()) return;
    this.logoBusy.set(true); this.logoError.set(''); this.logoMessage.set('');
    this.api.deleteLogo().pipe(switchMap(() => this.api.get())).subscribe({
      next: (settings) => { this.apply(settings, this.form.dirty); this.logoBusy.set(false); this.logoMessage.set('Logo supprimé.'); },
      error: () => { this.logoBusy.set(false); this.logoError.set('Impossible de supprimer le logo.'); },
    });
  }

  previewURL(): string | null { const current=this.settings(); return current ? this.api.logoURL(current) : null; }

  fieldDescription(control: FormControl<string>, id: string): string | null {
    return control.touched && control.invalid ? id : null;
  }

  fieldError(control: FormControl<string>, label: string, maximum: number): string {
    if (control.hasError('required')) return `Indiquez ${label}.`;
    if (control.hasError('email')) return 'Saisissez une adresse email valide.';
    return `${label.charAt(0).toUpperCase()}${label.slice(1)} doit contenir au plus ${maximum} caractères.`;
  }

  private apply(settings: SellerSettings, preserveDraft = false): void {
    this.settings.set(settings);
    if (!preserveDraft) this.form.reset({legalName:settings.legalName,address:settings.address,postalCode:settings.postalCode,
      locality:settings.locality,country:settings.country,uid:settings.uid??'',vatNumber:settings.vatNumber??'',
      email:settings.email,phone:settings.phone});
  }
}

function nullable(value: string): string | null { const trimmed=value.trim(); return trimmed===''?null:trimmed; }
function sameValues(left: object, right: object): boolean { return JSON.stringify(left) === JSON.stringify(right); }
