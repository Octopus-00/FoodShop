import { A11yModule } from '@angular/cdk/a11y';
import { Component, ElementRef, HostListener, inject, OnInit, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { AdminCompanyShopDateExceptionsApiService } from '../../data-access/admin-company-shop-date-exceptions-api.service';
import { CompanyShopDateException, CompanyShopExceptionRange, companyShopExceptionValidation, normalizedCompanyShopReason, sortedCompanyShopRanges } from '../../data-access/admin-company-shop-date-exceptions.models';

type DialogMode = 'create' | 'edit' | 'delete' | null;
@Component({ selector: 'app-admin-company-shop-date-exceptions', imports: [A11yModule, MatButtonModule], templateUrl: './admin-company-shop-date-exceptions.html', styleUrl: './admin-company-shop-date-exceptions.scss' })
export class AdminCompanyShopDateExceptionsPage implements OnInit {
  private readonly api = inject(AdminCompanyShopDateExceptionsApiService);
  @ViewChild('dateInput') private dateInput?: ElementRef<HTMLInputElement>;
  private trigger: HTMLElement | null = null;
  readonly loading = signal(true); readonly busy = signal(false); readonly error = signal(''); readonly message = signal(''); readonly validation = signal(''); readonly items = signal<CompanyShopDateException[]>([]); readonly mode = signal<DialogMode>(null); readonly selected = signal<CompanyShopDateException | null>(null); readonly date = signal(''); readonly reason = signal(''); readonly ranges = signal<CompanyShopExceptionRange[]>([]);
  ngOnInit(): void { this.load(); }
  load(stale = false): void { this.loading.set(true); this.api.listCompanyShopDateExceptions().subscribe({ next: (value) => { this.items.set(value.items); this.loading.set(false); if (stale) this.error.set("L'exception a été modifiée entre-temps. La liste a été rechargée."); }, error: () => { this.loading.set(false); this.error.set("Impossible de charger les exceptions d'ouverture."); } }); }
  openCreate(event?: Event): void { this.open('create', null, event); }
  openEdit(item: CompanyShopDateException, event?: Event): void { this.open('edit', item, event); }
  openDelete(item: CompanyShopDateException, event?: Event): void { this.open('delete', item, event); }
  close(): void { if (this.busy() || this.mode() === null) return; this.finish(); }
  setDate(event: Event): void { this.date.set((event.target as HTMLInputElement).value); this.validation.set(''); }
  setReason(event: Event): void { this.reason.set((event.target as HTMLTextAreaElement).value); this.validation.set(''); }
  setRange(index: number, field: 'start' | 'end', event: Event): void { const value = (event.target as HTMLInputElement).value; this.ranges.update((ranges) => ranges.map((range, position) => position === index ? { ...range, [field]: value } : range)); this.validation.set(''); }
  addRange(): void { if (this.ranges().length < 16) this.ranges.update((ranges) => [...ranges, { start: '08:00', end: '17:00' }]); }
  removeRange(index: number): void { this.ranges.update((ranges) => ranges.filter((_, position) => position !== index)); this.validation.set(''); }
  save(): void {
    if (this.busy()) return;
    const problem = companyShopExceptionValidation(this.date(), this.reason(), this.ranges()); this.validation.set(problem ?? '');
    if (problem) { this.dateInput?.nativeElement.focus(); return; }
    this.busy.set(true); this.error.set('');
    const input = { exception_date: this.date(), reason: normalizedCompanyShopReason(this.reason()), ranges: sortedCompanyShopRanges(this.ranges()) };
    const current = this.selected(); const request = this.mode() === 'edit' && current ? this.api.updateCompanyShopDateException(current.id, { ...input, expected_updated_at: current.updatedAt }) : this.api.createCompanyShopDateException(input);
    request.subscribe({ next: (value) => { this.items.update((items) => this.sorted(this.mode() === 'edit' ? items.map((item) => item.id === value.id ? value : item) : [...items, value])); this.busy.set(false); this.message.set(this.mode() === 'edit' ? "Exception d'ouverture enregistrée." : "Exception d'ouverture ajoutée."); this.finish(); }, error: (failure: unknown) => { this.busy.set(false); const code = responseErrorCode(failure); if (code === 'company_shop_exception_date_exists') this.validation.set('Une exception existe déjà pour cette date.'); else if (code === 'stale_company_shop_exception') { this.finish(); this.load(true); } else this.error.set("Impossible d'enregistrer l'exception d'ouverture."); } });
  }
  remove(): void { const current = this.selected(); if (!current || this.busy()) return; this.busy.set(true); this.error.set(''); this.api.deleteCompanyShopDateException(current.id, current.updatedAt).subscribe({ next: () => { this.items.update((items) => items.filter((item) => item.id !== current.id)); this.busy.set(false); this.message.set("Exception d'ouverture supprimée."); this.finish(); }, error: (failure: unknown) => { this.busy.set(false); if (responseErrorCode(failure) === 'stale_company_shop_exception') { this.finish(); this.load(true); } else this.error.set("Impossible de supprimer l'exception d'ouverture."); } }); }
  @HostListener('document:keydown.escape') onEscape(): void { this.close(); }
  private open(mode: DialogMode, item: CompanyShopDateException | null, event?: Event): void { this.trigger = event?.currentTarget instanceof HTMLElement ? event.currentTarget : null; this.selected.set(item); this.date.set(item?.exceptionDate ?? ''); this.reason.set(item?.reason ?? ''); this.ranges.set(item?.ranges.map((range) => ({ ...range })) ?? []); this.validation.set(''); this.error.set(''); this.message.set(''); this.mode.set(mode); }
  private finish(): void { const trigger = this.trigger; this.mode.set(null); this.selected.set(null); this.validation.set(''); this.trigger = null; if (trigger?.isConnected) queueMicrotask(() => trigger.focus()); }
  private sorted(items: CompanyShopDateException[]): CompanyShopDateException[] { return [...items].sort((left, right) => left.exceptionDate.localeCompare(right.exceptionDate) || left.id.length - right.id.length || left.id.localeCompare(right.id)); }
}
function responseErrorCode(value: unknown): string | null { if (typeof value !== 'object' || value === null) return null; const body = (value as Record<string, unknown>)['error']; if (typeof body !== 'object' || body === null) return null; const detail = (body as Record<string, unknown>)['error']; if (typeof detail !== 'object' || detail === null) return null; const code = (detail as Record<string, unknown>)['code']; return typeof code === 'string' ? code : null; }
