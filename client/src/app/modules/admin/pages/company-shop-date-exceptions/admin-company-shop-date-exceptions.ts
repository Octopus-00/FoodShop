import { A11yModule } from '@angular/cdk/a11y';
import { Component, ElementRef, HostListener, inject, OnInit, QueryList, signal, ViewChild, ViewChildren } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { AdminCompanyShopDateExceptionsApiService } from '../../data-access/admin-company-shop-date-exceptions-api.service';
import { CompanyShopDateException, CompanyShopExceptionRange, companyShopExceptionValidation, normalizedCompanyShopReason, sortedCompanyShopRanges } from '../../data-access/admin-company-shop-date-exceptions.models';

type DialogMode = 'create' | 'edit' | 'delete' | null;

@Component({ selector: 'app-admin-company-shop-date-exceptions', imports: [A11yModule, MatButtonModule], templateUrl: './admin-company-shop-date-exceptions.html', styleUrl: './admin-company-shop-date-exceptions.scss' })
/** Gère les ouvertures ou fermetures datées qui remplacent ponctuellement le planning Company récurrent. */
export class AdminCompanyShopDateExceptionsPage implements OnInit {
  private readonly api = inject(AdminCompanyShopDateExceptionsApiService);
  @ViewChild('dateInput') private dateInput?: ElementRef<HTMLInputElement>;
  @ViewChild('reasonInput') private reasonInput?: ElementRef<HTMLTextAreaElement>;
  @ViewChild('createButton', { read: ElementRef }) private createButton?: ElementRef<HTMLButtonElement>;
  @ViewChildren('rangeStart') private rangeStarts?: QueryList<ElementRef<HTMLInputElement>>;
  private trigger: HTMLElement | null = null;
  private loadGeneration = 0;

  readonly loading = signal(true);
  readonly loaded = signal(false);
  readonly busy = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly validation = signal('');
  readonly conflict = signal('');
  readonly items = signal<CompanyShopDateException[]>([]);
  readonly mode = signal<DialogMode>(null);
  readonly selected = signal<CompanyShopDateException | null>(null);
  readonly date = signal('');
  readonly reason = signal('');
  readonly ranges = signal<CompanyShopExceptionRange[]>([]);

  ngOnInit(): void { this.load(); }
  load(stale = false): void {
    const generation = ++this.loadGeneration;
    this.loading.set(true);
    this.api.listCompanyShopDateExceptions().subscribe({
      next: (value) => {
        if (generation !== this.loadGeneration) return;
        this.items.set(value.items);
        this.loaded.set(true);
        this.loading.set(false);
        this.error.set(stale ? "L'exception a été modifiée entre-temps. La liste a été rechargée." : '');
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.loading.set(false);
        this.error.set("Impossible de charger les exceptions d'accès. Réessayez.");
      },
    });
  }

  openCreate(event?: Event): void { this.open('create', null, event); }
  openEdit(item: CompanyShopDateException, event?: Event): void { this.open('edit', item, event); }
  openDelete(item: CompanyShopDateException, event?: Event): void { this.open('delete', item, event); }
  close(): void { if (this.busy() || this.mode() === null) return; this.finish(); }
  setDate(event: Event): void { this.date.set((event.target as HTMLInputElement).value); this.clearFeedback(); }
  setReason(event: Event): void { this.reason.set((event.target as HTMLTextAreaElement).value); this.clearFeedback(); }
  setRange(index: number, field: 'start' | 'end', event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.ranges.update((ranges) => ranges.map((range, position) => position === index ? { ...range, [field]: value } : range));
    this.clearFeedback();
  }
  addRange(): void {
    if (this.ranges().length < 16) this.ranges.update((ranges) => [...ranges, { start: '08:00', end: '17:00' }]);
    this.clearFeedback();
  }
  removeRange(index: number): void {
    this.ranges.update((ranges) => ranges.filter((_, position) => position !== index));
    this.clearFeedback();
  }

  // La date est civile ; les plages sont normalisées avant de former le DTO de création ou d'édition.
  save(): void {
    if (this.busy() || (this.mode() !== 'create' && this.mode() !== 'edit')) return;
    const problem = companyShopExceptionValidation(this.date(), this.reason(), this.ranges());
    this.validation.set(problem ?? '');
    if (problem) { this.focusFirstInvalid(); return; }
    this.busy.set(true);
    this.error.set('');
    this.conflict.set('');
    const input = { exception_date: this.date(), reason: normalizedCompanyShopReason(this.reason()), ranges: sortedCompanyShopRanges(this.ranges()) };
    const current = this.selected();
    const editing = this.mode() === 'edit' && current !== null;
    const request = editing
      ? this.api.updateCompanyShopDateException(current.id, { ...input, expected_updated_at: current.updatedAt })
      : this.api.createCompanyShopDateException(input);
    request.subscribe({
      next: (value) => {
        ++this.loadGeneration;
        this.items.update((items) => this.sorted(editing ? items.map((item) => item.id === value.id ? value : item) : [...items, value]));
        this.loaded.set(true);
        this.loading.set(false);
        this.busy.set(false);
        this.message.set(editing ? "Exception d'accès enregistrée." : "Exception d'accès ajoutée.");
        this.finish();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        const code = responseErrorCode(failure);
        if (code === 'company_shop_exception_date_exists') this.validation.set('Une exception existe déjà pour cette date.');
        else if (code === 'stale_company_shop_exception' && editing) this.refreshStaleEdit(current.id);
        else if (code === 'stale_company_shop_exception') { this.finish(); this.load(true); }
        else this.error.set("Impossible d'enregistrer l'exception d'accès.");
      },
    });
  }

  remove(): void {
    const current = this.selected();
    if (!current || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.api.deleteCompanyShopDateException(current.id, current.updatedAt).subscribe({
      next: () => {
        ++this.loadGeneration;
        this.items.update((items) => items.filter((item) => item.id !== current.id));
        this.busy.set(false);
        this.message.set("Exception d'accès supprimée.");
        this.finish(true);
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        if (responseErrorCode(failure) === 'stale_company_shop_exception') { this.finish(); this.load(true); }
        else this.error.set("Impossible de supprimer l'exception d'accès.");
      },
    });
  }

  @HostListener('document:keydown.escape') onEscape(): void { this.close(); }
  private clearFeedback(): void { this.validation.set(''); this.conflict.set(''); }
  private focusFirstInvalid(): void {
    if (companyShopExceptionValidation(this.date(), '', []) !== null) this.dateInput?.nativeElement.focus();
    else if (companyShopExceptionValidation(this.date(), this.reason(), []) !== null) this.reasonInput?.nativeElement.focus();
    else this.rangeStarts?.first?.nativeElement.focus();
  }
  private open(mode: DialogMode, item: CompanyShopDateException | null, event?: Event): void {
    this.trigger = event?.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    this.selected.set(item);
    this.date.set(item?.exceptionDate ?? '');
    this.reason.set(item?.reason ?? '');
    this.ranges.set(item?.ranges.map((range) => ({ ...range })) ?? []);
    this.clearFeedback();
    this.error.set('');
    this.message.set('');
    this.mode.set(mode);
  }
  private finish(deleted = false): void {
    const trigger = this.trigger;
    this.mode.set(null);
    this.selected.set(null);
    this.clearFeedback();
    this.trigger = null;
    const restore = () => {
      const target = deleted ? this.createButton?.nativeElement : (trigger?.isConnected ? trigger : this.createButton?.nativeElement);
      if (target?.isConnected) target.focus();
    };
    if (deleted) setTimeout(restore, 0);
    else queueMicrotask(restore);
  }
  private refreshStaleEdit(id: string): void {
    const generation = ++this.loadGeneration;
    this.busy.set(true);
    this.api.listCompanyShopDateExceptions().subscribe({
      next: (value) => {
        if (generation !== this.loadGeneration) return;
        this.items.set(value.items);
        this.loaded.set(true);
        this.loading.set(false);
        this.busy.set(false);
        const latest = value.items.find((item) => item.id === id);
        if (latest) {
          this.selected.set(latest);
          this.conflict.set("Cette exception a changé côté serveur. Votre brouillon est conservé ; vérifiez-le avant de l'enregistrer à nouveau.");
        } else {
          this.finish();
          this.error.set("Cette exception n'existe plus. La liste a été rechargée.");
        }
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.busy.set(false);
        this.conflict.set("Impossible d'actualiser cette exception. Fermez le formulaire puis réessayez.");
      },
    });
  }
  private sorted(items: CompanyShopDateException[]): CompanyShopDateException[] {
    return [...items].sort((left, right) => left.exceptionDate.localeCompare(right.exceptionDate) || left.id.length - right.id.length || left.id.localeCompare(right.id));
  }
}

function responseErrorCode(value: unknown): string | null {
  if (typeof value !== 'object' || value === null) return null;
  const body = (value as Record<string, unknown>)['error'];
  if (typeof body !== 'object' || body === null) return null;
  const detail = (body as Record<string, unknown>)['error'];
  if (typeof detail !== 'object' || detail === null) return null;
  const code = (detail as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
