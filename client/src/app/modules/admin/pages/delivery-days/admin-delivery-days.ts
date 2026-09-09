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
export class AdminDeliveryDaysPage implements OnInit {
  private readonly api = inject(AdminDeliveryDaysApiService);
  @ViewChildren('dayCheckbox') private checkboxes?: QueryList<ElementRef<HTMLInputElement>>;

  readonly dayNames = dayNames;
  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly dirty = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly validation = signal('');
  readonly configuration = signal<DeliveryDaysConfiguration | null>(null);
  readonly days = signal<DeliveryDay[]>([]);

  ngOnInit(): void {
    this.load();
  }

  load(stale = false): void {
    this.loading.set(true);
    this.api.getDeliveryDays().subscribe({
      next: (value) => {
        this.apply(value);
        this.loading.set(false);
        if (stale) {
          this.error.set(
            'Les jours de livraison ont été modifiés entre-temps. Les données ont été rechargées.',
          );
        }
      },
      error: () => {
        this.loading.set(false);
        this.error.set('Impossible de charger les jours de livraison.');
      },
    });
  }

  setActive(index: number, event: Event): void {
    const active = (event.target as HTMLInputElement).checked;
    const days = this.days().map((day, dayIndex) =>
      dayIndex === index ? { ...day, active } : { ...day },
    );
    this.days.set(days);
    this.dirty.set(true);
    this.message.set('');
    this.validation.set(deliveryDaysValidationError(days) ?? '');
  }

  submit(): void {
    const current = this.configuration();
    if (!current || this.saving()) return;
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
            this.load(true);
          } else {
            this.error.set("Impossible d'enregistrer les jours de livraison.");
          }
        },
      });
  }

  private apply(value: DeliveryDaysConfiguration): void {
    this.configuration.set(value);
    this.days.set(value.days.map((day) => ({ ...day })));
    this.dirty.set(false);
    this.validation.set('');
    this.error.set('');
  }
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
