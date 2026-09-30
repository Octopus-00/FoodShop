import { Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { TranslocoPipe } from '@jsverse/transloco';

import { CatalogCategory } from '../../../models/catalog.models';

export interface CatalogSubcategorySelection {
  readonly categoryId: string;
  readonly subcategoryId: string;
}

const categoryIcons: ReadonlyMap<string, string> = new Map([
  ['ÉPICERIE', 'grocery.svg'],
  ['BIÈRES', 'beer.svg'],
  ['BOISSONS', 'drinks.svg'],
  ['FRUITS + LÉGUMES', 'produce.svg'],
  ['FRUITS & LÉGUMES', 'produce.svg'],
  ['SPIRITUEUX', 'spirits.svg'],
  ['VIN', 'wine.svg'],
  ['PRODUITS LAITIERS', 'dairy.svg'],
  ['BOUCHERIE', 'butcher.svg'],
  ['ENTRETIEN ET NETTOYAGE', 'cleaning.svg'],
  ['CHARCUTERIE', 'charcuterie.svg'],
]);

const iconBasePath = '/icons/categories/';

/**
 * Composant de navigation présentationnel : le parent fournit sélection et états,
 * puis reçoit les intentions utilisateur par outputs. Il ne possède ni state ni API.
 */
@Component({
  selector: 'app-catalog-category-navigation',
  imports: [MatButtonModule, MatProgressSpinnerModule, TranslocoPipe],
  templateUrl: './category-navigation.html',
  styleUrl: './category-navigation.scss',
})
export class CatalogCategoryNavigation {
  readonly categories = input.required<readonly CatalogCategory[]>();
  readonly loading = input.required<boolean>();
  readonly hasError = input.required<boolean>();
  readonly selectedCategoryId = input.required<string | null>();
  readonly selectedSubcategoryId = input.required<string | null>();
  readonly expandedCategoryId = input.required<string | null>();
  readonly navigationId = input.required<string>();

  readonly allSelected = output<void>();
  readonly retryRequested = output<void>();
  readonly categorySelected = output<CatalogCategory>();
  readonly subcategorySelected = output<CatalogSubcategorySelection>();

  categoryIcon(category: CatalogCategory): string {
    // Le fallback garde toute nouvelle catégorie affichable sans modifier son nom ni son ordre.
    return iconBasePath + (categoryIcons.get(category.name) ?? 'generic-category.svg');
  }
}
