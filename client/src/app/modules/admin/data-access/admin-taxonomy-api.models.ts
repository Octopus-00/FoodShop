// Les tableaux suivent l'ordre persistant du catalogue ; updatedAt porte la version utilisée lors des mutations.
export interface AdminCategoryDto {
  id: string;
  name: string;
  active: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminSubcategoryDto {
  id: string;
  category_id: string;
  name: string;
  active: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminCategory {
  id: string;
  name: string;
  active: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface AdminSubcategory {
  id: string;
  categoryId: string;
  name: string;
  active: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface AdminTaxonomy {
  categories: AdminCategory[];
  subcategories: AdminSubcategory[];
}

export interface AdminCategoryInput {
  name: string;
  active: boolean;
}

export interface AdminCategoryUpdateInput extends AdminCategoryInput {
  expected_updated_at: string;
}

export interface AdminSubcategoryInput {
  category_id: string;
  name: string;
  active: boolean;
}

export interface AdminSubcategoryUpdateInput extends AdminSubcategoryInput {
  expected_updated_at: string;
}
