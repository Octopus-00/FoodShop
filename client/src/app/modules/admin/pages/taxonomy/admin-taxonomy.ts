import { A11yModule } from '@angular/cdk/a11y';
import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, ElementRef, HostListener, inject, OnInit, signal, ViewChild } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute, Router } from '@angular/router';
import { forkJoin } from 'rxjs';

import { AdminTaxonomyApiService } from '../../data-access/admin-taxonomy-api.service';
import { CatalogAudience, catalogAudience, catalogAudienceLabel } from '../../shared/catalog-audience';
import {
  AdminCategory,
  AdminSubcategory,
} from '../../data-access/admin-taxonomy-api.models';

type DialogMode =
  | 'create-category'
  | 'edit-category'
  | 'delete-category'
  | 'create-subcategory'
  | 'edit-subcategory'
  | 'delete-subcategory'
  | null;

interface CategoryGroup {
  category: AdminCategory;
  subcategories: AdminSubcategory[];
}

// Cette page compose catégories et sous-catégories d'une audience sans devenir l'autorité de leur ordre.
@Component({
  selector: 'app-admin-taxonomy',
  imports: [A11yModule, MatButtonModule],
  templateUrl: './admin-taxonomy.html',
  styleUrl: './admin-taxonomy.scss',
})
export class AdminTaxonomyPage implements OnInit {
  private readonly api = inject(AdminTaxonomyApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private loadGeneration = 0;
  private trigger: HTMLElement | null = null;

  @ViewChild('nameInput') private nameInput?: ElementRef<HTMLInputElement>;

  readonly loading = signal(true);
  readonly busy = signal(false);
  readonly error = signal('');
  readonly message = signal('');
  readonly validation = signal('');
  readonly categories = signal<AdminCategory[]>([]);
  readonly subcategories = signal<AdminSubcategory[]>([]);
  readonly mode = signal<DialogMode>(null);
  readonly selectedCategory = signal<AdminCategory | null>(null);
  readonly selectedSubcategory = signal<AdminSubcategory | null>(null);
  readonly name = signal('');
  readonly active = signal(true);
  readonly parentID = signal('');
  readonly audience = signal<CatalogAudience>('INDIVIDUAL');
  readonly audienceLabel = computed(() => catalogAudienceLabel(this.audience()));

  readonly hierarchy = computed<CategoryGroup[]>(() =>
    this.categories().map((category) => ({
      category,
      subcategories: this.subcategories().filter(
        (subcategory) => subcategory.categoryId === category.id,
      ),
    })),
  );

  readonly availableParents = computed(() => {
    const currentParentID = this.selectedSubcategory()?.categoryId;
    return this.categories().filter(
      (category) => category.active || category.id === currentParentID,
    );
  });

  ngOnInit(): void {
    this.route.queryParamMap.subscribe((params) => {
      const raw = params.get('customer_type');
      const next = catalogAudience(raw);
      if (raw !== null && raw !== next) {
        void this.router.navigate([], { relativeTo: this.route, queryParams: { customer_type: next }, queryParamsHandling: 'merge', replaceUrl: true });
        return;
      }
      this.audience.set(next);
      this.finishDialog(false);
      this.load();
    });
  }

  selectAudience(audience: CatalogAudience): void {
    if (this.busy() || audience === this.audience()) return;
    void this.router.navigate([], { relativeTo: this.route, queryParams: { customer_type: audience }, queryParamsHandling: 'merge' });
  }

  // Les deux listes sont chargées ensemble puis vérifiées avant de construire la hiérarchie locale.
  load(staleMessage = ''): void {
    const generation = ++this.loadGeneration;
    this.loading.set(true);
    this.error.set('');
    forkJoin({
      categories: this.api.listCategories(this.audience()),
      subcategories: this.api.listSubcategories(this.audience()),
    }).subscribe({
      next: ({ categories, subcategories }) => {
        if (generation !== this.loadGeneration) return;
        const categoryIDs = new Set(categories.map((category) => category.id));
        if (subcategories.some((subcategory) => !categoryIDs.has(subcategory.categoryId))) {
          this.loading.set(false);
          this.error.set('Impossible de charger les catégories et sous-catégories.');
          return;
        }
        this.categories.set(categories);
        this.subcategories.set(subcategories);
        this.loading.set(false);
        if (staleMessage) this.error.set(staleMessage);
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.loading.set(false);
        this.error.set('Impossible de charger les catégories et sous-catégories.');
      },
    });
  }

  openCreateCategory(event?: Event): void {
    this.open('create-category', null, null, event);
  }

  openEditCategory(category: AdminCategory, event?: Event): void {
    this.open('edit-category', category, null, event);
  }

  openDeleteCategory(category: AdminCategory, event?: Event): void {
    this.open('delete-category', category, null, event);
  }

  openCreateSubcategory(category: AdminCategory, event?: Event): void {
    if (!category.active) return;
    this.open('create-subcategory', category, null, event);
  }

  openEditSubcategory(subcategory: AdminSubcategory, event?: Event): void {
    this.open(
      'edit-subcategory',
      this.categories().find((category) => category.id === subcategory.categoryId) ?? null,
      subcategory,
      event,
    );
  }

  openDeleteSubcategory(subcategory: AdminSubcategory, event?: Event): void {
    this.open(
      'delete-subcategory',
      this.categories().find((category) => category.id === subcategory.categoryId) ?? null,
      subcategory,
      event,
    );
  }

  closeDialog(): void {
    if (this.busy() || this.mode() === null) return;
    this.finishDialog();
  }

  setName(event: Event): void {
    this.name.set((event.target as HTMLInputElement).value);
    this.validation.set('');
  }

  setActive(event: Event): void {
    this.active.set((event.target as HTMLInputElement).checked);
  }

  setParent(event: Event): void {
    this.parentID.set((event.target as HTMLSelectElement).value);
    this.validation.set('');
  }

  saveCategory(): void {
    if (this.busy()) return;
    const name = this.validName();
    if (name === null) return;
    this.busy.set(true);
    this.error.set('');
    const current = this.selectedCategory();
    const request = this.mode() === 'edit-category' && current
      ? this.api.updateCategory(current.id, {
          name,
          active: this.active(),
          expected_updated_at: current.updatedAt,
        }, this.audience())
      : this.api.createCategory({ name, active: this.active() }, this.audience());
    request.subscribe({
      next: () => {
        this.busy.set(false);
        this.message.set(current ? 'Catégorie enregistrée.' : 'Catégorie ajoutée.');
        this.finishDialog();
        this.load();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        const code = responseErrorCode(failure);
        if (code === 'category_name_exists') {
          this.validation.set('Une catégorie portant ce nom existe déjà.');
          this.nameInput?.nativeElement.focus();
        } else if (code === 'stale_category') {
          this.finishDialog();
          this.load('La catégorie a été modifiée entre-temps. Les données ont été rechargées.');
        } else {
          this.error.set("Impossible d’enregistrer la catégorie.");
        }
      },
    });
  }

  toggleCategory(category: AdminCategory): void {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.api.updateCategory(category.id, {
      name: category.name,
      active: !category.active,
      expected_updated_at: category.updatedAt,
    }, this.audience()).subscribe({
      next: () => {
        this.busy.set(false);
        this.message.set('Catégorie enregistrée.');
        this.load();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        if (responseErrorCode(failure) === 'stale_category') {
          this.load('La catégorie a été modifiée entre-temps. Les données ont été rechargées.');
        } else {
          this.error.set("Impossible d’enregistrer la catégorie.");
        }
      },
    });
  }

  deleteCategory(): void {
    const current = this.selectedCategory();
    if (!current || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.api.deleteCategory(current.id, current.updatedAt, this.audience()).subscribe({
      next: () => {
        this.busy.set(false);
        this.message.set('Catégorie supprimée.');
        this.finishDialog();
        this.load();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        const code = responseErrorCode(failure);
        if (code === 'category_in_use') {
          this.error.set(
            'Cette catégorie ne peut pas être supprimée car elle contient encore des sous-catégories.',
          );
        } else if (code === 'stale_category') {
          this.finishDialog();
          this.load('La catégorie a été modifiée entre-temps. Les données ont été rechargées.');
        } else {
          this.error.set('Impossible de supprimer la catégorie.');
        }
      },
    });
  }

  // L'ordre proposé est persistant seulement après la réponse autoritaire du backend.
  moveCategory(categoryID: string, offset: -1 | 1): void {
    if (this.busy()) return;
    const current = this.categories();
    const index = current.findIndex((category) => category.id === categoryID);
    const target = index + offset;
    if (index < 0 || target < 0 || target >= current.length) return;
    const proposed = swap(current, index, target);
    const audience = this.audience();
    this.busy.set(true);
    this.error.set('');
    this.message.set('');
    this.api.reorderCategories(proposed.map((category) => category.id), audience).subscribe({
      next: (categories) => {
        this.busy.set(false);
        if (this.audience() !== audience) return;
        this.categories.set(categories);
        this.message.set('Ordre des catégories enregistré.');
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        if (this.audience() !== audience) return;
        if (isOrderConflict(failure, 'category_order_conflict')) {
          this.load("L’ordre des catégories a changé. Les données ont été rechargées.");
        } else {
          this.error.set("Impossible de modifier l’ordre des catégories.");
        }
      },
    });
  }

  saveSubcategory(): void {
    if (this.busy()) return;
    const name = this.validName();
    if (name === null) return;
    const categoryID = this.parentID();
    if (!this.availableParents().some((category) => category.id === categoryID)) {
      this.validation.set('La catégorie sélectionnée est invalide.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    const current = this.selectedSubcategory();
    const moved = current !== null && current.categoryId !== categoryID;
    const request = this.mode() === 'edit-subcategory' && current
      ? this.api.updateSubcategory(current.id, {
          category_id: categoryID,
          name,
          active: this.active(),
          expected_updated_at: current.updatedAt,
        }, this.audience())
      : this.api.createSubcategory({ category_id: categoryID, name, active: this.active() }, this.audience());
    request.subscribe({
      next: () => {
        this.busy.set(false);
        this.message.set(current ? 'Sous-catégorie enregistrée.' : 'Sous-catégorie ajoutée.');
        this.finishDialog();
        this.load();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        const code = responseErrorCode(failure);
        if (code === 'subcategory_name_exists') {
          this.validation.set(
            'Une sous-catégorie portant ce nom existe déjà dans cette catégorie.',
          );
          this.nameInput?.nativeElement.focus();
        } else if (code === 'parent_category_inactive') {
          this.validation.set('La catégorie sélectionnée est inactive.');
        } else if (code === 'subcategory_in_use' && moved) {
          this.error.set(
            'Cette sous-catégorie ne peut pas être déplacée car elle est utilisée par un ou plusieurs produits.',
          );
        } else if (code === 'stale_subcategory') {
          this.finishDialog();
          this.load(
            'La sous-catégorie a été modifiée entre-temps. Les données ont été rechargées.',
          );
        } else {
          this.error.set("Impossible d’enregistrer la sous-catégorie.");
        }
      },
    });
  }

  toggleSubcategory(subcategory: AdminSubcategory): void {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.api.updateSubcategory(subcategory.id, {
      category_id: subcategory.categoryId,
      name: subcategory.name,
      active: !subcategory.active,
      expected_updated_at: subcategory.updatedAt,
    }, this.audience()).subscribe({
      next: () => {
        this.busy.set(false);
        this.message.set('Sous-catégorie enregistrée.');
        this.load();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        const code = responseErrorCode(failure);
        if (code === 'parent_category_inactive') {
          this.error.set('La catégorie sélectionnée est inactive.');
        } else if (code === 'stale_subcategory') {
          this.load(
            'La sous-catégorie a été modifiée entre-temps. Les données ont été rechargées.',
          );
        } else {
          this.error.set("Impossible d’enregistrer la sous-catégorie.");
        }
      },
    });
  }

  deleteSubcategory(): void {
    const current = this.selectedSubcategory();
    if (!current || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.api.deleteSubcategory(current.id, current.updatedAt, this.audience()).subscribe({
      next: () => {
        this.busy.set(false);
        this.message.set('Sous-catégorie supprimée.');
        this.finishDialog();
        this.load();
      },
      error: (failure: unknown) => {
        this.busy.set(false);
        const code = responseErrorCode(failure);
        if (code === 'subcategory_in_use') {
          this.error.set(
            'Cette sous-catégorie ne peut pas être supprimée car elle est utilisée par un ou plusieurs produits.',
          );
        } else if (code === 'stale_subcategory') {
          this.finishDialog();
          this.load(
            'La sous-catégorie a été modifiée entre-temps. Les données ont été rechargées.',
          );
        } else {
          this.error.set('Impossible de supprimer la sous-catégorie.');
        }
      },
    });
  }

  // Le réordonnancement reste limité aux enfants de la catégorie sélectionnée.
  moveSubcategory(categoryID: string, subcategoryID: string, offset: -1 | 1): void {
    if (this.busy()) return;
    const siblings = this.subcategories().filter(
      (subcategory) => subcategory.categoryId === categoryID,
    );
    const index = siblings.findIndex((subcategory) => subcategory.id === subcategoryID);
    const target = index + offset;
    if (index < 0 || target < 0 || target >= siblings.length) return;
    const proposed = swap(siblings, index, target);
    const audience = this.audience();
    this.busy.set(true);
    this.error.set('');
    this.message.set('');
    this.api
      .reorderSubcategories(
        categoryID,
        proposed.map((subcategory) => subcategory.id),
        audience,
      )
      .subscribe({
        next: (subcategories) => {
          this.busy.set(false);
          if (this.audience() !== audience) return;
          const current = this.subcategories();
          this.subcategories.set(
            this.categories().flatMap((category) =>
              category.id === categoryID
                ? subcategories
                : current.filter((subcategory) => subcategory.categoryId === category.id),
            ),
          );
          this.message.set('Ordre des sous-catégories enregistré.');
        },
        error: (failure: unknown) => {
          this.busy.set(false);
          if (this.audience() !== audience) return;
          if (isOrderConflict(failure, 'subcategory_order_conflict')) {
            this.load("L’ordre des sous-catégories a changé. Les données ont été rechargées.");
          } else {
            this.error.set("Impossible de modifier l’ordre des sous-catégories.");
          }
        },
      });
  }

  @HostListener('document:keydown.escape')
  onEscape(): void {
    this.closeDialog();
  }

  private open(
    mode: DialogMode,
    category: AdminCategory | null,
    subcategory: AdminSubcategory | null,
    event?: Event,
  ): void {
    if (this.busy()) return;
    this.trigger = event?.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    this.selectedCategory.set(category);
    this.selectedSubcategory.set(subcategory);
    this.name.set(mode === 'create-subcategory' ? '' : subcategory?.name ?? category?.name ?? '');
    this.active.set(subcategory?.active ?? category?.active ?? true);
    this.parentID.set(subcategory?.categoryId ?? category?.id ?? '');
    this.validation.set('');
    this.error.set('');
    this.message.set('');
    this.mode.set(mode);
  }

  private validName(): string | null {
    const value = this.name().trim();
    if (value.length === 0) {
      this.validation.set('Le nom est obligatoire.');
      this.nameInput?.nativeElement.focus();
      return null;
    }
    if ([...value].length > 255) {
      this.validation.set('Le nom ne peut pas dépasser 255 caractères.');
      this.nameInput?.nativeElement.focus();
      return null;
    }
    return value;
  }

  private finishDialog(restoreFocus = true): void {
    const trigger = this.trigger;
    this.mode.set(null);
    this.selectedCategory.set(null);
    this.selectedSubcategory.set(null);
    this.validation.set('');
    this.trigger = null;
    if (restoreFocus && trigger?.isConnected) queueMicrotask(() => trigger.focus());
  }
}

function swap<T>(values: T[], left: number, right: number): T[] {
  const copy = [...values];
  [copy[left], copy[right]] = [copy[right], copy[left]];
  return copy;
}

function isOrderConflict(value: unknown, code: string): boolean {
  return (
    (value instanceof HttpErrorResponse && value.status === 409) || responseErrorCode(value) === code
  );
}

function responseErrorCode(value: unknown): string | null {
  if (typeof value !== 'object' || value === null) return null;
  const response = value as Record<string, unknown>;
  const body = response['error'];
  if (typeof body !== 'object' || body === null) return null;
  const error = (body as Record<string, unknown>)['error'];
  if (typeof error !== 'object' || error === null) return null;
  const code = (error as Record<string, unknown>)['code'];
  return typeof code === 'string' ? code : null;
}
