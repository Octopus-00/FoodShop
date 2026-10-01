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
  ['grocery', 'grocery.svg'],
  ['beer', 'beer.svg'],
  ['drinks', 'drinks.svg'],
  ['produce', 'produce.svg'],
  ['spirits', 'spirits.svg'],
  ['wine', 'wine.svg'],
  ['dairy', 'dairy.svg'],
  ['butcher', 'butcher.svg'],
  ['cleaning', 'cleaning.svg'],
  ['charcuterie', 'charcuterie.svg'],
  ['generic-category', 'generic-category.svg'],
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
    // La clé technique reste stable entre les langues. Une clé future ou inconnue
    // conserve une illustration sûre sans dépendre du libellé traduit.
    return iconBasePath + (categoryIcons.get(category.iconKey) ?? 'generic-category.svg');
  }
}
