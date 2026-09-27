import { CdkTrapFocus } from '@angular/cdk/a11y';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, ElementRef, inject, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import {
  AdminProductImportPlan,
  AdminProductImportPlanDto,
  AdminProductImportResult,
} from '../../data-access/admin-products-api.models';
import {
  AdminProductsApiService,
  mapProductImportPlan,
} from '../../data-access/admin-products-api.service';
import { CatalogAudience, catalogAudience } from '../../shared/catalog-audience';

const maxImportBytes = 8 * 1024 * 1024;
const initialChangeLimit = 25;
const coreFieldLabels: Readonly<Record<string, string>> = {
  name: 'Nom',
  detail: 'Détail',
  unit: 'Unité de vente',
  unit_quantity: "Quantité d'unités",
  unit_content_value: 'Contenu',
  unit_content_unit: 'Unité du contenu',
  weight_kg: 'Poids du conditionnement',
  origin: 'Origine',
  tax_category_id: 'Catégorie de TVA',
  minimum_stock: 'Seuil de stock',
};

// Cette page orchestre lecture locale, dry-run serveur, confirmation puis application du même contenu validé.
@Component({
  selector: 'app-admin-product-import',
  imports: [CdkTrapFocus, MatButtonModule, RouterLink],
  templateUrl: './admin-product-import.html',
  styleUrl: './admin-product-import.scss',
})
export class AdminProductImportPage {
  private readonly api = inject(AdminProductsApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readGeneration = 0;
  private requestGeneration = 0;
  private importTrigger: HTMLElement | null = null;

  @ViewChild('validationTitle') private validationTitle?: ElementRef<HTMLElement>;
  @ViewChild('finalTitle') private finalTitle?: ElementRef<HTMLElement>;

  readonly audience = signal<CatalogAudience>(
    catalogAudience(this.route.snapshot.queryParamMap.get('customer_type')),
  );
  readonly selectedFile = signal<File | null>(null);
  readonly selectedContent = signal<string | null>(null);
  readonly validatedContent = signal<string | null>(null);
  readonly idempotencyKey = signal<string | null>(null);
  readonly validationResult = signal<AdminProductImportPlan | null>(null);
  readonly finalResult = signal<AdminProductImportResult | null>(null);
  readonly reading = signal(false);
  readonly validating = signal(false);
  readonly importing = signal(false);
  readonly confirmDialog = signal(false);
  readonly localError = signal('');
  readonly requestError = signal('');
  readonly importConflict = signal(false);
  readonly changeLimit = signal(initialChangeLimit);
  readonly createLimit = signal(initialChangeLimit);

  // file.text() préserve le JSON brut ; choisir un fichier invalide les résultats de la sélection précédente.
  async selectFile(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.item(0) ?? null;
    const generation = ++this.readGeneration;
    this.requestGeneration++;
    this.clearResults();
    this.selectedFile.set(file);
    this.selectedContent.set(null);
    this.reading.set(false);
    this.localError.set('');
    if (file === null) return;
    if (file.size === 0) {
      this.localError.set('Le fichier JSON est vide.');
      return;
    }
    if (file.size > maxImportBytes) {
      this.localError.set('Le fichier dépasse la limite de 8 Mio.');
      return;
    }
    this.reading.set(true);
    try {
      const content = await file.text();
      if (generation !== this.readGeneration) return;
      if (content.length === 0) {
        this.localError.set('Le fichier JSON est vide.');
        return;
      }
      this.selectedContent.set(content);
    } catch {
      if (generation === this.readGeneration) {
        this.localError.set('Impossible de lire ce fichier.');
      }
    } finally {
      if (generation === this.readGeneration) this.reading.set(false);
    }
  }

  // Le dry-run serveur produit le plan V1 ou V2 sans appliquer de mutation au catalogue.
  validateFile(): void {
    const content = this.selectedContent();
    if (content === null || this.reading() || this.validating() || this.importing()) return;
    const generation = ++this.requestGeneration;
    this.validating.set(true);
    this.requestError.set('');
    this.importConflict.set(false);
    this.finalResult.set(null);
    this.changeLimit.set(initialChangeLimit);
    this.createLimit.set(initialChangeLimit);
    this.idempotencyKey.set(null);
    this.api.validateProductsImport(content).subscribe({
      next: (plan) => {
        if (generation !== this.requestGeneration) return;
        void this.acceptValidatedPlan(plan, content, generation);
      },
      error: (failure: unknown) => {
        if (generation !== this.requestGeneration) return;
        this.validating.set(false);
        const plan = importPlanFromFailure(failure);
        if (plan !== null) {
          this.validationResult.set(plan);
          this.validatedContent.set(content);
        } else {
          this.validationResult.set(null);
          this.validatedContent.set(null);
          this.requestError.set(validationFailureMessage(failure));
        }
        this.focusValidationResult();
      },
    });
  }

  visibleChanges() {
    const plan = this.validationResult();
    const changes = plan === null ? [] : plan.schemaVersion === 1
      ? plan.changes
      : plan.operations.filter((operation) => operation.operation === 'update');
    return changes.slice(0, this.changeLimit());
  }

  visibleCreates() {
    const plan = this.validationResult();
    return plan?.schemaVersion === 2
      ? plan.operations.filter((operation) => operation.operation === 'create').slice(0, this.createLimit())
      : [];
  }

  createdResults() {
    const result = this.finalResult();
    return result?.schemaVersion === 2
      ? result.operations.filter((operation) => operation.operation === 'create')
      : [];
  }

  showMoreChanges(): void {
    this.changeLimit.update((value) => value + initialChangeLimit);
  }

  showMoreCreates(): void {
    this.createLimit.update((value) => value + initialChangeLimit);
  }

  actionableCount(plan: AdminProductImportPlan | AdminProductImportResult | null = this.validationResult()): number {
    if (plan === null) return 0;
    return plan.schemaVersion === 1 ? plan.summary.updated : plan.summary.created + plan.summary.updated;
  }

  audienceLabel(audience: CatalogAudience): string {
    return audience === 'INDIVIDUAL' ? 'Particuliers' : 'Entreprises';
  }

  canImport(): boolean {
    const plan = this.validationResult();
    return plan !== null && plan.valid && this.actionableCount(plan) > 0 &&
      this.validatedContent() !== null && this.finalResult() === null &&
      (plan.schemaVersion === 1 || this.idempotencyKey() !== null) &&
      !this.validating() && !this.importing();
  }

  requestImport(event: Event): void {
    if (!this.canImport()) return;
    this.importTrigger = event.currentTarget as HTMLElement;
    this.confirmDialog.set(true);
  }

  cancelImport(): void {
    if (this.importing()) return;
    this.confirmDialog.set(false);
    const target = this.importTrigger;
    queueMicrotask(() => target?.focus());
  }

  // L'application réutilise exactement validatedContent et ajoute la clé d'idempotence exigée par V2.
  confirmImport(): void {
    const content = this.validatedContent();
    const validation = this.validationResult();
    if (content === null || validation === null || !this.canImport()) return;
    const key = validation.schemaVersion === 2 ? this.idempotencyKey() : null;
    if (validation.schemaVersion === 2 && key === null) return;
    const generation = ++this.requestGeneration;
    this.confirmDialog.set(false);
    this.importing.set(true);
    this.requestError.set('');
    this.importConflict.set(false);
    const request = validation.schemaVersion === 2
      ? this.api.importProducts(content, key ?? undefined)
      : this.api.importProducts(content);
    request.subscribe({
      next: (plan) => {
        if (generation !== this.requestGeneration) return;
        this.importing.set(false);
        this.finalResult.set(plan);
        this.validationResult.set(plan);
        queueMicrotask(() => this.finalTitle?.nativeElement.focus());
      },
      error: (failure: unknown) => {
        if (generation !== this.requestGeneration) return;
        this.importing.set(false);
        const plan = importPlanFromFailure(failure);
        if (plan !== null) this.validationResult.set(plan);
        if (failure instanceof HttpErrorResponse && failure.status === 409 && httpErrorCode(failure) === 'idempotency_conflict') {
          this.requestError.set('La clé de sécurité de cet import ne correspond plus au contenu.');
        } else if (failure instanceof HttpErrorResponse && failure.status === 409) {
          this.importConflict.set(true);
          this.requestError.set('Le catalogue a changé depuis la validation. Revalidez le fichier.');
        } else if (failure instanceof HttpErrorResponse && failure.status === 422) {
          this.requestError.set('Le serveur a refusé les modifications après revalidation.');
        } else {
          this.requestError.set('Impossible d’importer les modifications. Réessayez.');
        }
        this.focusValidationResult();
      },
    });
  }

  revalidateFile(): void {
    this.validateFile();
  }

  returnAfterSuccess(): void {
    const result = this.finalResult();
    if (result === null) return;
    void this.router.navigate(['/admin/products'], {
      queryParams: { customer_type: this.audience() },
      state: { productsImportResult: {
        created: result.schemaVersion === 2 ? result.summary.created : 0,
        updated: result.summary.updated,
      } },
    });
  }

  fileSize(): string {
    const size = this.selectedFile()?.size ?? 0;
    if (size < 1024) return `${size} octet${size === 1 ? '' : 's'}`;
    if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} Kio`;
    return `${(size / (1024 * 1024)).toFixed(1)} Mio`;
  }

  fieldLabel(path: string): string {
    const core = coreFieldLabels[path];
    if (core !== undefined) return core;
    const publication = /^publications\[(INDIVIDUAL|COMPANY)\]\.(category_id|subcategory_id|price_cents|active)$/.exec(path);
    if (publication === null) return 'Champ du produit';
    const audience = publication[1] === 'INDIVIDUAL' ? 'Particuliers' : 'Entreprises';
    const labels: Readonly<Record<string, string>> = {
      category_id: 'Catégorie',
      subcategory_id: 'Sous-catégorie',
      price_cents: 'Prix HT',
      active: 'État',
    };
    const label = labels[publication[2]] ?? 'Publication';
    return `${label} — ${audience}`;
  }

  private clearResults(): void {
    this.validatedContent.set(null);
    this.idempotencyKey.set(null);
    this.validationResult.set(null);
    this.finalResult.set(null);
    this.requestError.set('');
    this.importConflict.set(false);
    this.confirmDialog.set(false);
    this.changeLimit.set(initialChangeLimit);
    this.createLimit.set(initialChangeLimit);
  }

  private async acceptValidatedPlan(plan: AdminProductImportPlan, content: string, generation: number): Promise<void> {
    let key: string | null = null;
    if (plan.schemaVersion === 2 && plan.valid) {
      try {
        key = await productImportIdempotencyKey(content);
      } catch {
        if (generation !== this.requestGeneration) return;
        this.validating.set(false);
        this.validationResult.set(plan);
        this.validatedContent.set(content);
        this.requestError.set('Impossible de préparer cet import sécurisé. Réessayez.');
        this.focusValidationResult();
        return;
      }
    }
    if (generation !== this.requestGeneration) return;
    this.idempotencyKey.set(key);
    this.validating.set(false);
    this.validationResult.set(plan);
    this.validatedContent.set(content);
    this.focusValidationResult();
  }

  private focusValidationResult(): void {
    queueMicrotask(() => this.validationTitle?.nativeElement.focus());
  }
}

function importPlanFromFailure(failure: unknown): AdminProductImportPlan | null {
  if (!(failure instanceof HttpErrorResponse) || (failure.status !== 409 && failure.status !== 422)) return null;
  const value = failure.error;
  if (!isImportPlanDto(value)) return null;
  return mapProductImportPlan(value);
}

function isImportPlanDto(value: unknown): value is AdminProductImportPlanDto {
  if (typeof value !== 'object' || value === null) return false;
  const candidate = value as Record<string, unknown>;
  return typeof candidate['valid'] === 'boolean' && typeof candidate['summary'] === 'object' && candidate['summary'] !== null &&
    (Array.isArray(candidate['changes']) || Array.isArray(candidate['operations'])) && Array.isArray(candidate['errors']) &&
    typeof candidate['errors_truncated'] === 'boolean';
}

function httpErrorCode(failure: HttpErrorResponse): string | null {
  const body = failure.error;
  if (typeof body !== 'object' || body === null) return null;
  const error = (body as Record<string, unknown>)['error'];
  if (typeof error !== 'object' || error === null) return null;
  const code = (error as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}

export async function productImportIdempotencyKey(content: string): Promise<string> {
  const digest = await globalThis.crypto.subtle.digest('SHA-256', new TextEncoder().encode(content));
  const hex = Array.from(new Uint8Array(digest), (value) => value.toString(16).padStart(2, '0')).join('');
  return `product-import-v2-${hex}`;
}

function validationFailureMessage(failure: unknown): string {
  if (failure instanceof HttpErrorResponse) {
    if (failure.status === 400) return 'Le fichier JSON est invalide ou son schéma n’est pas supporté.';
    if (failure.status === 413) return 'Le fichier dépasse la limite de 8 Mio.';
    if (failure.status === 415) return 'Un fichier au format JSON est requis.';
  }
  return 'Impossible de valider le fichier. Réessayez.';
}
