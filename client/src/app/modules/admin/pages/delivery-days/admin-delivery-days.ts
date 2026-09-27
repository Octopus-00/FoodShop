import { Component, ElementRef, inject, OnInit, QueryList, signal, ViewChildren } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';

import { AdminDeliveryDaysApiService } from '../../data-access/admin-delivery-days-api.service';
import {
  DeliveryDay,
  DeliveryDaysConfiguration,
  deliveryDaysValidationError,
} from '../../data-access/admin-delivery-days.models';

const dayNames = ['Lundi', 'Mardi', 'Mercredi', 'Jeudi', 'Vendredi', 'Samedi', 'Dimanche'];

@Component({
  selector: 'app-admin-delivery-days',
  imports: [MatButtonModule],
  templateUrl: './admin-delivery-days.html',
  styleUrl: './admin-delivery-days.scss',
})
/** Édite la règle hebdomadaire générale des jours de livraison. */
export class AdminDeliveryDaysPage implements OnInit {
  private readonly api = inject(AdminDeliveryDaysApiService);
  @ViewChildren('dayCheckbox') private checkboxes?: QueryList<ElementRef<HTMLInputElement>>;
  private loadGeneration = 0;
  private draftRevision = 0;

  readonly dayNames = dayNames;
  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly dirty = signal(false);
  readonly reloadNeeded = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly validation = signal('');
  readonly configuration = signal<DeliveryDaysConfiguration | null>(null);
  readonly days = signal<DeliveryDay[]>([]);

  ngOnInit(): void {
    this.load();
  }

  // La génération ignore les réponses anciennes ; preserveDraft évite de perdre une saisie lors d'un conflit.
  load(preserveDraft = false, stale = false): void {
    const generation = ++this.loadGeneration;
    const revision = this.draftRevision;
    const draft = preserveDraft || this.dirty() ? copyDays(this.days()) : null;
    this.loading.set(true);
    this.api.getDeliveryDays().subscribe({
      next: (value) => {
        if (generation !== this.loadGeneration) return;
        const changedDuringLoad = this.dirty() && revision !== this.draftRevision;
        this.apply(value, changedDuringLoad ? copyDays(this.days()) : draft);
        this.reloadNeeded.set(false);
        this.loading.set(false);
        if (stale) {
          this.error.set(
            'La configuration a été modifiée côté serveur. Votre sélection est conservée : vérifiez-la avant de l’enregistrer à nouveau.',
          );
        }
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.loading.set(false);
        this.error.set('Impossible de charger les jours de livraison. Réessayez.');
      },
    });
  }

  retry(): void { this.load(this.dirty(), this.reloadNeeded()); }

  setActive(index: number, event: Event): void {
    const active = (event.target as HTMLInputElement).checked;
    const days = this.days().map((day, dayIndex) =>
      dayIndex === index ? { ...day, active } : { ...day },
    );
    this.days.set(days);
    this.draftRevision++;
    this.dirty.set(true);
    this.message.set('');
    this.validation.set(deliveryDaysValidationError(days) ?? '');
  }

  // Les sept jours ISO sont renvoyés ensemble afin de sauvegarder une configuration hebdomadaire cohérente.
  submit(): void {
    const current = this.configuration();
    if (!current || this.saving() || this.loading() || this.reloadNeeded()) return;
    const problem = deliveryDaysValidationError(this.days());
    this.validation.set(problem ?? '');
    if (problem) {
      this.checkboxes?.first?.nativeElement.focus();
      return;
    }
    this.saving.set(true);
    this.error.set('');
    this.message.set('');
    this.api
      .updateDeliveryDays({
        expected_version: current.version,
        days: this.days().map((day) => ({
          day_of_week: day.dayOfWeek,
          active: day.active,
        })),
      })
      .subscribe({
        next: (value) => {
          this.apply(value);
          this.saving.set(false);
          this.message.set('Jours de livraison enregistrés.');
        },
        error: (failure: unknown) => {
          this.saving.set(false);
          if (responseErrorCode(failure) === 'stale_delivery_days') {
            this.reloadNeeded.set(true);
            this.load(true, true);
          } else {
            this.error.set("Impossible d'enregistrer les jours de livraison.");
          }
        },
      });
  }

  private apply(value: DeliveryDaysConfiguration, draft: DeliveryDay[] | null = null): void {
    this.configuration.set(value);
    this.days.set(draft ?? copyDays(value.days));
    this.dirty.set(draft !== null);
    this.validation.set(deliveryDaysValidationError(this.days()) ?? '');
    this.error.set('');
  }
}

function copyDays(days: DeliveryDay[]): DeliveryDay[] {
  return days.map((day) => ({ ...day }));
}

function responseErrorCode(value: unknown): string | null {
  if (typeof value !== 'object' || value === null) return null;
  const response = value as Record<string, unknown>;
  const body = response['error'];
  if (typeof body !== 'object' || body === null) return null;
  const envelope = body as Record<string, unknown>;
  const detail = envelope['error'];
  if (typeof detail !== 'object' || detail === null) return null;
  const code = (detail as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
