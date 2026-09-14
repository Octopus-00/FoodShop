export type CatalogAudience = 'INDIVIDUAL' | 'COMPANY';

export function catalogAudience(value: string | null): CatalogAudience {
  return value === 'COMPANY' ? 'COMPANY' : 'INDIVIDUAL';
}

export function catalogAudienceLabel(value: CatalogAudience): string {
  return value === 'COMPANY' ? 'Entreprises' : 'Particuliers';
}
