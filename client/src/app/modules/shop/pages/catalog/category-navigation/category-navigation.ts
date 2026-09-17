import { Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';

import { CatalogCategory } from '../../../models/catalog.models';

export interface CatalogSubcategorySelection {
  readonly categoryId: string;
  readonly subcategoryId: string;
}

@Component({
  selector: 'app-catalog-category-navigation',
  imports: [MatButtonModule, MatProgressSpinnerModule],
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
}
