import { A11yModule } from '@angular/cdk/a11y';
import { Component, ElementRef, HostListener, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { AdminCompanyShopScheduleApiService } from '../../data-access/admin-company-shop-schedule-api.service';
import { CompanyShopSchedule, scheduleValidationError, ShopScheduleDay } from '../../data-access/admin-company-shop-schedule.models';

const dayNames = ['Lundi', 'Mardi', 'Mercredi', 'Jeudi', 'Vendredi', 'Samedi', 'Dimanche'];
const timePattern = /^([01]\d|2[0-3]):[0-5]\d$/;
type Bound = 'start' | 'end';

@Component({
  selector: 'app-admin-company-shop-schedule',
  imports: [A11yModule, MatButtonModule],
  templateUrl: './admin-company-shop-schedule.html',
  styleUrl: './admin-company-shop-schedule.scss',
})
/** Édite le planning récurrent d'accès au Shop pour les Company, séparé des exceptions datées. */
export class AdminCompanyShopSchedulePage implements OnInit {
  private readonly api = inject(AdminCompanyShopScheduleApiService);
  private readonly host: ElementRef<HTMLElement> = inject(ElementRef);
  private loadGeneration = 0;
  private draftRevision = 0;
  private dialogTrigger: HTMLElement | null = null;

  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly dirty = signal(false);
  readonly reloadNeeded = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly validation = signal('');
  readonly confirmClosed = signal(false);
  readonly schedule = signal<CompanyShopSchedule | null>(null);
  readonly days = signal<ShopScheduleDay[]>([]);
  readonly fieldErrors = signal<Record<string, string>>({});
  readonly dayErrors = signal<Record<number, string>>({});
  readonly dayNames = dayNames;

  ngOnInit(): void { this.load(); }

  load(preserveDraft = false): void {
    const generation = ++this.loadGeneration;
    const revision = this.draftRevision;
    this.loading.set(true);
    this.api.getCompanyShopSchedule().subscribe({
      next: (value) => {
        if (generation !== this.loadGeneration) return;
        const keepDraft = preserveDraft || (this.dirty() && revision !== this.draftRevision);
        this.apply(value, keepDraft);
        this.reloadNeeded.set(false);
        this.loading.set(false);
        this.error.set(preserveDraft
          ? 'Ces horaires ont été modifiés entre-temps. Votre saisie est conservée : vérifiez-la avant de l’enregistrer à nouveau.'
          : '');
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.loading.set(false);
        this.error.set('Impossible de charger les horaires. Réessayez.');
      },
    });
  }

  retry(): void { this.load(this.reloadNeeded() || this.dirty()); }

  // Chaque plage HH:MM appartient à un jour ; la validation croisée empêche chevauchements et ordre invalide.
  addRange(dayIndex: number): void {
    this.change((days) => days[dayIndex].ranges.push({ start: '08:00', end: '12:00' }));
  }
  removeRange(dayIndex: number, rangeIndex: number): void {
    this.change((days) => days[dayIndex].ranges.splice(rangeIndex, 1));
  }
  setStart(dayIndex: number, rangeIndex: number, event: Event): void {
    this.change((days) => days[dayIndex].ranges[rangeIndex].start = (event.target as HTMLInputElement).value);
  }
  setEnd(dayIndex: number, rangeIndex: number, event: Event): void {
    this.change((days) => days[dayIndex].ranges[rangeIndex].end = (event.target as HTMLInputElement).value);
  }
  setMidnight(dayIndex: number, rangeIndex: number): void {
    this.change((days) => days[dayIndex].ranges[rangeIndex].end = '24:00');
  }

  fieldError(dayIndex: number, rangeIndex: number, bound: Bound): string {
    return this.fieldErrors()[`${dayIndex}-${rangeIndex}-${bound}`] ?? '';
  }
  dayError(dayIndex: number): string { return this.dayErrors()[dayIndex] ?? ''; }

  // Le backend reste l'autorité de persistance et de concurrence pour la configuration complète.
  submit(event?: Event): void {
    if (this.saving() || this.loading() || this.reloadNeeded() || !this.schedule()) return;
    this.updateValidation(this.days());
    if (this.validation()) {
      queueMicrotask(() => this.host.nativeElement.querySelector<HTMLInputElement>('input[aria-invalid="true"]')?.focus());
      return;
    }
    if (this.days().every((day) => day.ranges.length === 0)) {
      this.dialogTrigger = event?.currentTarget instanceof HTMLElement ? event.currentTarget :
        this.host.nativeElement.querySelector<HTMLElement>('.save-button');
      this.confirmClosed.set(true);
      return;
    }
    this.save();
  }

  confirmClosedWeek(): void { this.confirmClosed.set(false); this.save(); }
  closeDialog(): void {
    if (!this.confirmClosed()) return;
    const trigger = this.dialogTrigger;
    this.confirmClosed.set(false);
    if (trigger?.isConnected) trigger.focus();
    this.dialogTrigger = null;
  }
  @HostListener('document:keydown.escape') onEscape(): void { this.closeDialog(); }

  private save(): void {
    const current = this.schedule();
    if (!current || this.saving() || this.reloadNeeded()) return;
    this.saving.set(true);
    this.error.set('');
    this.message.set('');
    this.api.updateCompanyShopSchedule({
      expected_version: current.version,
      days: this.days().map((day) => ({
        day_of_week: day.dayOfWeek,
        ranges: day.ranges.map((range) => ({ ...range })),
      })),
    }).subscribe({
      next: (value) => {
        this.apply(value);
        this.saving.set(false);
        this.message.set('Horaires enregistrés.');
      },
      error: (failure) => {
        this.saving.set(false);
        if (failure.error?.error?.code === 'stale_shop_schedule') {
          this.reloadNeeded.set(true);
          this.load(true);
        } else {
          this.error.set("Impossible d'enregistrer les horaires.");
        }
      },
    });
  }

  private change(update: (days: ShopScheduleDay[]) => void): void {
    const days = copyDays(this.days());
    update(days);
    this.days.set(days);
    this.draftRevision++;
    this.dirty.set(true);
    this.message.set('');
    this.updateValidation(days);
  }

  private apply(value: CompanyShopSchedule, preserveDraft = false): void {
    this.schedule.set(value);
    if (preserveDraft) {
      this.updateValidation(this.days());
      return;
    }
    this.days.set(copyDays(value.days));
    this.dirty.set(false);
    this.updateValidation(value.days);
    this.error.set('');
  }

  private updateValidation(days: ShopScheduleDay[]): void {
    this.validation.set(scheduleValidationError(days) ?? '');
    const fields: Record<string, string> = {};
    const dayErrors: Record<number, string> = {};
    for (const [dayIndex, day] of days.entries()) {
      let previousEnd = -1;
      for (const [rangeIndex, range] of day.ranges.entries()) {
        const start = timePattern.test(range.start);
        const end = timePattern.test(range.end) || range.end === '24:00';
        const prefix = `${dayIndex}-${rangeIndex}`;
        if (!start) fields[`${prefix}-start`] = 'Saisissez une heure de début au format HH:mm, de 00:00 à 23:59.';
        if (!end) fields[`${prefix}-end`] = 'Saisissez une heure de fin au format HH:mm, jusqu’à 24:00.';
        if (!start || !end) continue;
        const startMinutes = minutes(range.start);
        const endMinutes = minutes(range.end);
        if (startMinutes >= endMinutes) {
          fields[`${prefix}-end`] = 'La fin doit être après le début, sans traverser minuit.';
        } else if (startMinutes <= previousEnd) {
          const relation = startMinutes === previousEnd ? 'adjacentes' : 'chevauchantes';
          dayErrors[dayIndex] = `Les plages ${rangeIndex} et ${rangeIndex + 1} sont ${relation}. Corrigez le début de la plage ${rangeIndex + 1}.`;
          fields[`${prefix}-start`] = `Plages ${relation} avec la plage précédente.`;
        }
        previousEnd = endMinutes;
      }
    }
    this.fieldErrors.set(fields);
    this.dayErrors.set(dayErrors);
  }
}

function copyDays(days: ShopScheduleDay[]): ShopScheduleDay[] {
  return days.map((day) => ({ dayOfWeek: day.dayOfWeek, ranges: day.ranges.map((range) => ({ ...range })) }));
}

function minutes(value: string): number {
  const [hour, minute] = value.split(':').map(Number);
  return hour * 60 + minute;
}
