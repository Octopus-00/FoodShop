export type CatalogProductUnit =
  | 'KG'
  | 'G'
  | 'L'
  | 'ML'
  | 'PIECE'
  | 'BOUTEILLE'
  | 'COLIS';

// Les modèles ci-dessous sont la forme stable consommée par l'UI ; les noms et
// structures du transport HTTP restent confinés aux DTO et au mapper.
export interface CatalogSubcategory {
  readonly id: string;
  readonly name: string;
}

export interface CatalogCategory {
  readonly id: string;
  readonly name: string;
  readonly iconKey: string;
  readonly subcategories: readonly CatalogSubcategory[];
}

export interface CatalogPrice {
  // L'API fournit prix normal/effectif en centimes. L'affichage ne reconstitue pas
  // la règle commerciale et Checkout demeure l'autorité lors de la commande.
  readonly normalNetCents: number;
  readonly effectiveNetCents: number;
  readonly normalGrossCents: number;
  readonly effectiveGrossCents: number;
  readonly vatRate: string;
  readonly isPromotional: boolean;
}

export interface CatalogPromotionOffer {
  readonly minimumQuantity: number;
  readonly finalNetCents: number;
  readonly finalGrossCents: number;
}

export interface CatalogProduct {
  readonly id: string;
  readonly reference: string;
  readonly name: string;
  readonly detail: string | null;
  readonly categoryId: string;
  readonly subcategoryId: string;
  readonly price: CatalogPrice;
  readonly promotionOffer?: CatalogPromotionOffer | null;
  // `unit` est l'unité de vente ; contenu et poids décrivent le conditionnement.
  // Les anciennes unités restent représentables, sans être forcément commandables.
  readonly unit: CatalogProductUnit;
  readonly unitQuantity: string | null;
  readonly unitContentValue: string | null;
  readonly unitContentUnit: CatalogProductUnit | null;
  readonly weightKg: string | null;
  readonly origin: string | null;
  readonly available: boolean;
  readonly imageUrl: string;
  // Optional keeps manually-built legacy products compatible; API-mapped products
  // always expose the field, with null meaning that the original is the display fallback.
  readonly thumbnailUrl?: string | null;
  readonly hasImage: boolean;
}

export interface CatalogProductPage {
  readonly items: readonly CatalogProduct[];
  readonly page: number;
  readonly limit: number;
  readonly total: string;
}

export interface CatalogProductQuery {
	readonly companyId?: string;
  readonly categoryId?: string;
  readonly subcategoryId?: string;
  readonly query?: string;
  readonly page?: number;
  readonly limit?: number;
}
