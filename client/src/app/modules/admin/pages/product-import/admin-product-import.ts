import { CdkTrapFocus } from '@angular/cdk/a11y';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, ElementRef, inject, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import {
  AdminProductImportPlan,
  AdminProductImportPlanDto,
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
  readonly validationResult = signal<AdminProductImportPlan | null>(null);
  readonly finalResult = signal<AdminProductImportPlan | null>(null);
  readonly reading = signal(false);
  readonly validating = signal(false);
  readonly importing = signal(false);
  readonly confirmDialog = signal(false);
  readonly localError = signal('');
  readonly requestError = signal('');
  readonly importConflict = signal(false);
  readonly changeLimit = signal(initialChangeLimit);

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

  validateFile(): void {
    const content = this.selectedContent();
    if (content === null || this.reading() || this.validating() || this.importing()) return;
    const generation = ++this.requestGeneration;
    this.validating.set(true);
    this.requestError.set('');
    this.importConflict.set(false);
    this.finalResult.set(null);
    this.changeLimit.set(initialChangeLimit);
    this.api.validateProductsImport(content).subscribe({
      next: (plan) => {
        if (generation !== this.requestGeneration) return;
        this.validating.set(false);
        this.validationResult.set(plan);
        this.validatedContent.set(content);
        this.focusValidationResult();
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
    return this.validationResult()?.changes.slice(0, this.changeLimit()) ?? [];
  }

  showMoreChanges(): void {
    this.changeLimit.update((value) => value + initialChangeLimit);
  }

  canImport(): boolean {
    const plan = this.validationResult();
    return plan !== null && plan.valid && plan.summary.updated > 0 &&
      this.validatedContent() !== null && this.finalResult() === null &&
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

  confirmImport(): void {
    const content = this.validatedContent();
    if (content === null || !this.canImport()) return;
    const generation = ++this.requestGeneration;
    this.confirmDialog.set(false);
    this.importing.set(true);
    this.requestError.set('');
    this.importConflict.set(false);
    this.api.importProducts(content).subscribe({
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
        if (failure instanceof HttpErrorResponse && failure.status === 409) {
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
      state: { productsImported: result.summary.updated },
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
    this.validationResult.set(null);
    this.finalResult.set(null);
    this.requestError.set('');
    this.importConflict.set(false);
    this.confirmDialog.set(false);
    this.changeLimit.set(initialChangeLimit);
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
  const candidate = value as Partial<AdminProductImportPlanDto>;
  return typeof candidate.valid === 'boolean' && typeof candidate.summary === 'object' &&
    candidate.summary !== null && Array.isArray(candidate.changes) && Array.isArray(candidate.errors) &&
    typeof candidate.errors_truncated === 'boolean';
}

function validationFailureMessage(failure: unknown): string {
  if (failure instanceof HttpErrorResponse) {
    if (failure.status === 400) return 'Le fichier JSON est invalide ou son schéma n’est pas supporté.';
    if (failure.status === 413) return 'Le fichier dépasse la limite de 8 Mio.';
    if (failure.status === 415) return 'Un fichier au format JSON est requis.';
  }
  return 'Impossible de valider le fichier. Réessayez.';
}
